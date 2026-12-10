package com.oj.auth;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.oj.config.AppProperties;
import com.oj.repository.Models;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.SecureRandom;
import java.time.Duration;
import java.time.Instant;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.Map;
import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Component;

/**
 * JWT HS256：载荷含 userId、role、tokenVersion、type、jti、sub、iat、exp。
 * 直接使用配置字符串的原始字节作为 HMAC 密钥，与 Go 完全一致。
 */
@Component
public class JwtManager {

    public static final String TYPE_ACCESS = "access";
    public static final String TYPE_REFRESH = "refresh";

    private static final String HEADER = "{\"alg\":\"HS256\",\"typ\":\"JWT\"}";
    private static final Base64.Encoder ENCODER = Base64.getUrlEncoder().withoutPadding();
    private static final Base64.Decoder DECODER = Base64.getUrlDecoder();
    private static final SecureRandom RANDOM = new SecureRandom();

    private final byte[] secret;
    private final long accessTtlSeconds;
    private final long refreshTtlSeconds;
    private final StringRedisTemplate cache;
    private final ObjectMapper mapper = new ObjectMapper();

    public JwtManager(AppProperties properties, @Qualifier("cacheTemplate") StringRedisTemplate cache) {
        this.secret = properties.jwtSecret.getBytes(StandardCharsets.UTF_8);
        this.accessTtlSeconds = properties.jwtAccessTtl;
        this.refreshTtlSeconds = properties.jwtRefreshTtl;
        this.cache = cache;
    }

    public long accessTtlSeconds() {
        return accessTtlSeconds;
    }

    public String issueAccess(Models.UserRow user) {
        return sign(user, TYPE_ACCESS, accessTtlSeconds);
    }

    public String issueRefresh(Models.UserRow user) {
        return sign(user, TYPE_REFRESH, refreshTtlSeconds);
    }

    private String sign(Models.UserRow user, String type, long ttlSeconds) {
        long now = Instant.now().getEpochSecond();
        String jti = randomHex();
        Map<String, Object> payload = new LinkedHashMap<>();
        payload.put("userId", user.id);
        payload.put("role", user.role);
        payload.put("tokenVersion", user.tokenVersion);
        payload.put("type", type);
        payload.put("jti", jti);
        payload.put("sub", String.valueOf(user.id));
        payload.put("iat", now);
        payload.put("exp", now + ttlSeconds);
        try {
            String head = ENCODER.encodeToString(HEADER.getBytes(StandardCharsets.UTF_8));
            String body = ENCODER.encodeToString(mapper.writeValueAsBytes(payload));
            String signingInput = head + "." + body;
            return signingInput + "." + ENCODER.encodeToString(hmac(signingInput));
        } catch (Exception error) {
            throw new IllegalStateException("jwt sign failed", error);
        }
    }

    public JwtClaims parse(String raw, String expectedType) {
        if (raw == null || raw.isEmpty()) {
            return null;
        }
        String[] parts = raw.split("\\.");
        if (parts.length != 3) {
            return null;
        }
        try {
            String signingInput = parts[0] + "." + parts[1];
            byte[] expected = hmac(signingInput);
            byte[] actual = DECODER.decode(parts[2]);
            if (!MessageDigest.isEqual(expected, actual)) {
                return null;
            }
            Map<?, ?> header = mapper.readValue(DECODER.decode(parts[0]), Map.class);
            if (!"HS256".equals(header.get("alg"))) {
                return null;
            }
            Map<?, ?> payload = mapper.readValue(DECODER.decode(parts[1]), Map.class);
            String type = payload.get("type") instanceof String text ? text : null;
            if (!expectedType.equals(type)) {
                return null;
            }
            long exp = ((Number) payload.get("exp")).longValue();
            if (exp <= Instant.now().getEpochSecond()) {
                return null;
            }
            return new JwtClaims(
                    ((Number) payload.get("userId")).longValue(),
                    ((Number) payload.get("role")).intValue(),
                    ((Number) payload.get("tokenVersion")).longValue(),
                    type,
                    (String) payload.get("jti"),
                    exp);
        } catch (Exception error) {
            return null;
        }
    }

    public void logout(JwtClaims claims) {
        if (claims == null || claims.jti() == null || claims.jti().isEmpty()) {
            return;
        }
        long remaining = claims.expEpochSeconds() - Instant.now().getEpochSecond();
        if (remaining <= 0) {
            return;
        }
        cache.opsForValue().set("auth:blacklist:" + claims.jti(), "1", Duration.ofSeconds(remaining));
    }

    public boolean blacklisted(String jti) {
        if (jti == null || jti.isEmpty()) {
            return false;
        }
        Boolean exists = cache.hasKey("auth:blacklist:" + jti);
        return Boolean.TRUE.equals(exists);
    }

    private byte[] hmac(String input) throws Exception {
        Mac mac = Mac.getInstance("HmacSHA256");
        mac.init(new SecretKeySpec(secret, "HmacSHA256"));
        return mac.doFinal(input.getBytes(StandardCharsets.UTF_8));
    }

    private static String randomHex() {
        byte[] buffer = new byte[16];
        RANDOM.nextBytes(buffer);
        StringBuilder builder = new StringBuilder(32);
        for (byte value : buffer) {
            builder.append(Character.forDigit((value >> 4) & 0x0f, 16));
            builder.append(Character.forDigit(value & 0x0f, 16));
        }
        return builder.toString();
    }
}
