package com.oj.judge;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.oj.config.AppProperties;
import com.oj.constants.Enums;
import com.oj.dto.Dto;
import com.oj.httpx.Times;
import com.oj.notify.WsPublisher;
import com.oj.repository.SubmissionStore;
import jakarta.annotation.PostConstruct;
import jakarta.annotation.PreDestroy;
import java.time.Duration;
import java.time.LocalDateTime;
import java.util.List;
import java.util.Map;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.data.redis.connection.stream.Consumer;
import org.springframework.data.redis.connection.stream.MapRecord;
import org.springframework.data.redis.connection.stream.ReadOffset;
import org.springframework.data.redis.connection.stream.StreamOffset;
import org.springframework.data.redis.connection.stream.StreamReadOptions;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Component;

/** 消费 judge:results:&lt;owner&gt;：开始事件转 JUDGING，终态条件回写并推送。 */
@Component
public class ResultConsumer {

    private static final Logger log = LoggerFactory.getLogger(ResultConsumer.class);

    public static class ResultMessage {
        public int schemaVersion;
        public long submissionId;
        public String publicId;
        public String owner;
        public String status;
        public long judgeTimeMs;
        public long judgeMemoryKb;
        public String errorMessage;
        public List<Dto.CaseResult> details;
        public String traceId;
        public String finishedAt;
        public String startedAt;
    }

    private final SubmissionStore submissions;
    private final WsPublisher publisher;
    private final StringRedisTemplate queue;
    private final AppProperties properties;
    private final ObjectMapper mapper = new ObjectMapper();
    private final String stream;
    private final String group;
    private final String consumerName;
    private volatile boolean running = true;
    private Thread worker;

    public ResultConsumer(SubmissionStore submissions, WsPublisher publisher,
                          @Qualifier("queueTemplate") StringRedisTemplate queue, AppProperties properties) {
        this.submissions = submissions;
        this.publisher = publisher;
        this.queue = queue;
        this.properties = properties;
        this.stream = Enums.resultStream(properties.owner);
        this.group = Enums.resultGroup(properties.owner);
        this.consumerName = "spring-result-" + ProcessHandle.current().pid();
    }

    @PostConstruct
    public void start() {
        worker = new Thread(this::run, "result-consumer");
        worker.setDaemon(true);
        worker.start();
    }

    @PreDestroy
    public void stop() {
        running = false;
        if (worker != null) {
            worker.interrupt();
        }
    }

    private void run() {
        try {
            queue.opsForStream().createGroup(stream, ReadOffset.from("0"), group);
        } catch (Exception error) {
            String message = error.getMessage();
            if (message == null || !message.contains("BUSYGROUP")) {
                log.info("result consumer group create skipped: stream={} group={} err={}", stream, group,
                        message);
            }
        }
        log.info("result consumer started: stream={} group={} consumer={}", stream, group, consumerName);

        while (running) {
            List<MapRecord<String, String, String>> records;
            try {
                records = queue.<String, String>opsForStream().read(Consumer.from(group, consumerName),
                        StreamReadOptions.empty().count(10).block(Duration.ofSeconds(2)),
                        StreamOffset.create(stream, ReadOffset.lastConsumed()));
            } catch (Exception error) {
                if (!running) {
                    return;
                }
                log.warn("result xreadgroup failed: {}", error.toString());
                sleepQuietly();
                continue;
            }
            if (records == null) {
                continue;
            }
            for (MapRecord<String, String, String> record : records) {
                handle(record);
            }
        }
    }

    private void handle(MapRecord<String, String, String> record) {
        Map<String, String> values = record.getValue();
        String payload = values == null ? null : values.get("payload");
        if (payload == null || payload.isEmpty()) {
            log.warn("result message missing payload: id={}", record.getId());
            ack(record.getId().getValue());
            return;
        }
        ResultMessage result;
        try {
            result = mapper.readValue(payload, ResultMessage.class);
        } catch (Exception error) {
            log.warn("result message invalid json: id={} err={}", record.getId(), error.toString());
            ack(record.getId().getValue());
            return;
        }

        boolean startEvent = (result.status == null || result.status.isEmpty())
                && result.startedAt != null && !result.startedAt.isEmpty();
        if (startEvent) {
            try {
                submissions.markJudging(result.publicId, parseTime(result.startedAt));
            } catch (Exception error) {
                log.warn("mark judging failed: public_id={} err={}", result.publicId, error.toString());
                return;
            }
            ack(record.getId().getValue());
            return;
        }

        Integer status = Enums.submissionStatusDb(result.status);
        if (status == null || !Enums.isTerminalSubmission(status)) {
            log.warn("result message invalid status: public_id={} status={}", result.publicId, result.status);
            ack(record.getId().getValue());
            return;
        }

        String detailJson = marshalDetails(result.details);
        String errorMessage = null;
        if (result.errorMessage != null && !result.errorMessage.isEmpty()) {
            errorMessage = truncate(result.errorMessage, Enums.ERROR_MESSAGE_MAX_CHARS);
        }
        LocalDateTime finishedAt = parseTime(result.finishedAt);

        boolean applied;
        try {
            applied = submissions.applyResult(result.publicId, status, result.judgeTimeMs,
                    result.judgeMemoryKb, errorMessage, detailJson, finishedAt);
        } catch (Exception error) {
            log.warn("apply result failed: public_id={} err={}", result.publicId, error.toString());
            return;
        }
        if (!applied) {
            log.info("duplicate or already terminal result ignored: public_id={} status={}",
                    result.publicId, result.status);
            ack(record.getId().getValue());
            return;
        }

        if (result.submissionId > 0) {
            try {
                queue.opsForSet().remove(Enums.queuedSet(properties.owner), String.valueOf(result.submissionId));
            } catch (Exception error) {
                log.warn("remove queued set failed: submission={} err={}", result.submissionId, error.toString());
            }
        }
        publisher.publishResult(result.publicId, result.status, result.judgeTimeMs, result.judgeMemoryKb);
        ack(record.getId().getValue());
    }

    private String marshalDetails(List<Dto.CaseResult> details) {
        if (details == null || details.isEmpty()) {
            return null;
        }
        List<Dto.CaseResult> limited = details;
        int max = properties.judgeDetailMax;
        if (max > 0 && details.size() > max) {
            limited = details.subList(0, max);
        }
        try {
            return mapper.writeValueAsString(limited);
        } catch (Exception error) {
            return null;
        }
    }

    private void ack(String messageId) {
        try {
            queue.opsForStream().acknowledge(stream, group, messageId);
        } catch (Exception error) {
            log.warn("result xack failed: id={} err={}", messageId, error.toString());
        }
    }

    private static LocalDateTime parseTime(String value) {
        if (value != null && !value.isEmpty()) {
            LocalDateTime parsed = Times.toLocal(value);
            if (parsed != null) {
                return parsed;
            }
        }
        return Times.now();
    }

    private static String truncate(String value, int maxCodePoints) {
        int count = value.codePointCount(0, value.length());
        if (count <= maxCodePoints) {
            return value;
        }
        return value.substring(0, value.offsetByCodePoints(0, maxCodePoints));
    }

    private static void sleepQuietly() {
        try {
            Thread.sleep(1000);
        } catch (InterruptedException error) {
            Thread.currentThread().interrupt();
        }
    }
}
