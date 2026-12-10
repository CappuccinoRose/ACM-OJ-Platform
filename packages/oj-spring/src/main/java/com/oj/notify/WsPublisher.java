package com.oj.notify;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.oj.constants.Enums;
import java.util.LinkedHashMap;
import java.util.Map;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Component;

/** 终态结果发布到 Redis Pub/Sub，供所有实例扇出；只含契约允许字段。 */
@Component
public class WsPublisher {

    private static final Logger log = LoggerFactory.getLogger(WsPublisher.class);

    private final StringRedisTemplate pubsub;
    private final ObjectMapper mapper = new ObjectMapper();

    public WsPublisher(@Qualifier("pubsubTemplate") StringRedisTemplate pubsub) {
        this.pubsub = pubsub;
    }

    public void publishResult(String publicId, String status, long judgeTimeMs, long judgeMemoryKb) {
        Map<String, Object> payload = new LinkedHashMap<>();
        payload.put("type", "result");
        payload.put("publicId", publicId);
        payload.put("status", status);
        payload.put("judgeTimeMs", judgeTimeMs);
        payload.put("judgeMemoryKb", judgeMemoryKb);
        try {
            pubsub.convertAndSend(Enums.wsChannel(publicId), mapper.writeValueAsString(payload));
        } catch (Exception error) {
            log.warn("publish ws result failed: public_id={} err={}", publicId, error.toString());
        }
    }
}
