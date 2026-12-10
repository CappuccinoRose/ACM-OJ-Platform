package com.oj.queue;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.oj.config.AppProperties;
import com.oj.constants.Enums;
import java.util.Map;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.data.redis.connection.stream.MapRecord;
import org.springframework.data.redis.core.RedisOperations;
import org.springframework.data.redis.core.SessionCallback;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.StreamOperations;
import org.springframework.stereotype.Component;

/** 追加 judge:tasks:&lt;owner&gt; 并登记 judge:queued:&lt;owner&gt;；失败只记录，不回滚记录。 */
@Component
public class TaskPublisher {

    private static final Logger log = LoggerFactory.getLogger(TaskPublisher.class);

    private final StringRedisTemplate queue;
    private final ObjectMapper mapper = new ObjectMapper();
    private final String owner;

    public TaskPublisher(@Qualifier("queueTemplate") StringRedisTemplate queue, AppProperties properties) {
        this.queue = queue;
        this.owner = properties.owner;
    }

    public void publish(TaskMessage message) {
        try {
            String payload = mapper.writeValueAsString(message);
            String stream = Enums.taskStream(message.owner());
            queue.executePipelined(new SessionCallback<Object>() {
                @Override
                @SuppressWarnings("unchecked")
                public <K, V> Object execute(RedisOperations<K, V> operations) {
                    RedisOperations<String, String> typed = (RedisOperations<String, String>) operations;
                    StreamOperations<String, String, String> streams = typed.opsForStream();
                    streams.add(MapRecord.create(stream, Map.of("payload", payload)));
                    typed.opsForSet().add(Enums.queuedSet(message.owner()),
                            String.valueOf(message.submissionId()));
                    return null;
                }
            });
        } catch (Exception error) {
            log.warn("publish judge task failed: public_id={} err={}", message.publicId(), error.toString());
        }
    }
}
