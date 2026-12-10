package com.oj.notify;

import com.oj.constants.Enums;
import java.security.SecureRandom;
import java.time.Duration;
import java.util.HexFormat;
import java.util.List;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.script.DefaultRedisScript;
import org.springframework.stereotype.Component;

/** 一次性 WS 票据：48 位 hex，60 秒有效，GET+DEL 原子消费。 */
@Component
public class TicketStore {

    private static final String CONSUME_SCRIPT = """
            local value = redis.call('GET', KEYS[1])
            if value then
              redis.call('DEL', KEYS[1])
            end
            return value
            """;

    private static final DefaultRedisScript<String> CONSUME =
            new DefaultRedisScript<>(CONSUME_SCRIPT, String.class);
    private static final SecureRandom RANDOM = new SecureRandom();

    private final StringRedisTemplate cache;

    public TicketStore(@Qualifier("cacheTemplate") StringRedisTemplate cache) {
        this.cache = cache;
    }

    public String issue(long userId) {
        byte[] buffer = new byte[24];
        RANDOM.nextBytes(buffer);
        String ticket = HexFormat.of().formatHex(buffer);
        cache.opsForValue().set("ws:ticket:" + ticket, String.valueOf(userId),
                Duration.ofSeconds(Enums.WS_TICKET_TTL_SECONDS));
        return ticket;
    }

    public Long consume(String ticket) {
        if (ticket == null || ticket.isEmpty()) {
            return null;
        }
        String value = cache.execute(CONSUME, List.of("ws:ticket:" + ticket));
        if (value == null || value.isEmpty()) {
            return null;
        }
        try {
            return Long.parseLong(value);
        } catch (NumberFormatException error) {
            return null;
        }
    }
}
