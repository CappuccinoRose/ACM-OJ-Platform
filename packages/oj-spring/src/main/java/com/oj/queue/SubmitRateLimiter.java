package com.oj.queue;

import java.security.SecureRandom;
import java.util.HexFormat;
import java.util.List;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.script.DefaultRedisScript;
import org.springframework.stereotype.Component;

/** 提交接口按用户 1 次/秒的滑动窗口限流（Redis zset）。 */
@Component
public class SubmitRateLimiter {

    private static final String SCRIPT = """
            local key = KEYS[1]
            local now = tonumber(ARGV[1])
            local member = ARGV[2]
            local limit = tonumber(ARGV[3])
            local window = tonumber(ARGV[4])
            redis.call('ZREMRANGEBYSCORE', key, 0, now - window)
            local count = redis.call('ZCARD', key)
            if count >= limit then
              local oldest = redis.call('ZRANGE', key, 0, 0, 'WITHSCORES')
              local retry = window
              if oldest[2] then
                retry = window - (now - tonumber(oldest[2]))
              end
              if retry < 0 then retry = 0 end
              return {0, retry}
            end
            redis.call('ZADD', key, now, member)
            redis.call('PEXPIRE', key, window * 2)
            return {1, 0}
            """;

    private static final DefaultRedisScript<List> LIMIT_SCRIPT =
            new DefaultRedisScript<>(SCRIPT, List.class);
    private static final SecureRandom RANDOM = new SecureRandom();

    private final StringRedisTemplate limit;

    public SubmitRateLimiter(@Qualifier("limitTemplate") StringRedisTemplate limit) {
        this.limit = limit;
    }

    /** 返回 [allowed, retryAfterMs]。 */
    public long[] allow(long userId) {
        long now = System.currentTimeMillis();
        byte[] suffix = new byte[4];
        RANDOM.nextBytes(suffix);
        String member = userId + ":" + now + ":" + HexFormat.of().formatHex(suffix);
        List<?> result = limit.execute(LIMIT_SCRIPT, List.of("rate:submit:" + userId),
                String.valueOf(now), member, "1", "1000");
        if (result == null || result.size() != 2) {
            return new long[]{1, 0};
        }
        long allowed = result.get(0) instanceof Number number ? number.longValue() : 0;
        long retry = result.get(1) instanceof Number number ? number.longValue() : 0;
        return new long[]{allowed, retry};
    }
}
