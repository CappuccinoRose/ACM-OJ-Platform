package com.oj.statistic;

import com.oj.config.AppProperties;
import com.oj.constants.Enums;
import com.oj.httpx.ApiException;
import com.oj.httpx.Envelope;
import com.oj.httpx.ErrorCodes;
import com.oj.httpx.Params;
import com.oj.httpx.Respond;
import com.oj.httpx.Times;
import com.oj.repository.Models;
import com.oj.repository.StatisticStore;
import com.oj.repository.SubmissionStore;
import java.time.Duration;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.data.redis.connection.RedisConnection;
import org.springframework.data.redis.connection.stream.MapRecord;
import org.springframework.data.redis.connection.stream.PendingMessage;
import org.springframework.data.redis.core.RedisCallback;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.StreamOperations;
import org.springframework.data.domain.Range;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/** 平台概览、健康与死信。 */
@RestController
@RequestMapping("/api/v1")
public class StatisticController {

    private static final Logger log = LoggerFactory.getLogger(StatisticController.class);

    private final StatisticStore statistics;
    private final SubmissionStore submissions;
    private final StringRedisTemplate queue;
    private final AppProperties properties;

    public StatisticController(StatisticStore statistics, SubmissionStore submissions,
                               @Qualifier("queueTemplate") StringRedisTemplate queue,
                               AppProperties properties) {
        this.statistics = statistics;
        this.submissions = submissions;
        this.queue = queue;
        this.properties = properties;
    }

    @GetMapping("/stats/overview")
    public ResponseEntity<Envelope> overview() {
        Models.OverviewStats stats;
        try {
            stats = statistics.overview();
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        double rate = 0.0;
        if (stats.submissionCount > 0) {
            rate = (double) stats.acceptedSubmissionCount / (double) stats.submissionCount;
        }
        Map<String, Object> distribution = new LinkedHashMap<>();
        distribution.put("EASY", stats.easyCount);
        distribution.put("MEDIUM", stats.mediumCount);
        distribution.put("HARD", stats.hardCount);
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("userCount", stats.userCount);
        body.put("problemCount", stats.problemCount);
        body.put("submissionCount", stats.submissionCount);
        body.put("acceptedSubmissionCount", stats.acceptedSubmissionCount);
        body.put("acceptanceRate", rate);
        body.put("difficultyDistribution", distribution);
        return Respond.ok(body);
    }

    @GetMapping("/admin/health")
    public ResponseEntity<Envelope> health() {
        String status = "UP";
        long backlog = 0;
        try {
            String pong = queue.execute((RedisCallback<String>) RedisConnection::ping);
            if (!"PONG".equals(pong)) {
                status = "DOWN";
            }
        } catch (Exception error) {
            status = "DOWN";
        }
        if ("UP".equals(status)) {
            try {
                Long size = queue.opsForStream().size(Enums.taskStream(properties.owner));
                backlog = size == null ? 0 : size;
            } catch (Exception error) {
                backlog = 0;
            }
        }

        long pelOldest = 0;
        try {
            org.springframework.data.redis.connection.stream.PendingMessages pending = queue.opsForStream().pending(
                    Enums.resultStream(properties.owner), Enums.resultGroup(properties.owner),
                    Range.unbounded(), 1L);
            if (pending != null && !pending.isEmpty()) {
                PendingMessage oldest = pending.get(0);
                Duration idle = oldest.getElapsedTimeSinceLastDelivery();
                if (idle != null && idle.getSeconds() > 0) {
                    pelOldest = idle.getSeconds();
                }
            }
        } catch (Exception error) {
            pelOldest = 0;
        }

        long heartbeatMissing = 0;
        try {
            List<Long> ids = submissions.listJudgingIds();
            for (Long id : ids) {
                Boolean exists = queue.hasKey("judge:heartbeat:" + id);
                if (!Boolean.TRUE.equals(exists)) {
                    heartbeatMissing++;
                }
            }
        } catch (Exception error) {
            heartbeatMissing = 0;
        }

        long dlqCount = 0;
        try {
            Long size = queue.opsForStream().size("judge:results:dlq:" + properties.owner);
            dlqCount = size == null ? 0 : size;
        } catch (Exception error) {
            dlqCount = 0;
        }

        return Respond.ok(new com.oj.dto.Dto.Health(status, backlog, pelOldest, heartbeatMissing,
                dlqCount, Times.formatNow()));
    }

    @GetMapping("/admin/dlq")
    public ResponseEntity<Envelope> dlq(jakarta.servlet.http.HttpServletRequest request) {
        int page = Params.page(request.getParameter("page"), 1);
        int pageSize = Params.pageSize(request.getParameter("pageSize"),
                properties.pageSizeDefault, properties.pageSizeMax);
        String stream = "judge:results:dlq:" + properties.owner;

        long total;
        try {
            Long size = queue.opsForStream().size(stream);
            total = size == null ? 0 : size;
        } catch (Exception error) {
            log.warn("dlq xlen failed: {}", error.toString());
            throw new ApiException(ErrorCodes.INTERNAL);
        }

        List<com.oj.dto.Dto.DlqEntry> items = new ArrayList<>();
        long end = (long) page * pageSize;
        if (end > 0) {
            List<MapRecord<String, String, String>> messages;
            try {
                int limit = end > Integer.MAX_VALUE ? Integer.MAX_VALUE : (int) end;
                StreamOperations<String, String, String> streams = queue.<String, String>opsForStream();
                messages = streams.reverseRange(stream, Range.unbounded(),
                        org.springframework.data.redis.connection.Limit.limit().count(limit));
            } catch (Exception error) {
                log.warn("dlq xrevrange failed: {}", error.toString());
                throw new ApiException(ErrorCodes.INTERNAL);
            }
            if (messages != null) {
                long start = (long) (page - 1) * pageSize;
                if (start < messages.size()) {
                    int from = (int) start;
                    int to = (int) Math.min(start + pageSize, messages.size());
                    for (MapRecord<String, String, String> message : messages.subList(from, to)) {
                        Map<String, String> values = message.getValue();
                        items.add(new com.oj.dto.Dto.DlqEntry(
                                message.getId().getValue(),
                                properties.owner,
                                valueOf(values, "source"),
                                valueOf(values, "reason"),
                                Times.formatFailedAt(valueOf(values, "failedAt"))));
                    }
                }
            }
        }

        Map<String, Object> body = new LinkedHashMap<>();
        body.put("items", items);
        body.put("total", total);
        return Respond.ok(body);
    }

    private static String valueOf(Map<String, String> values, String key) {
        if (values == null) {
            return "";
        }
        String value = values.get(key);
        return value == null ? "" : value;
    }
}
