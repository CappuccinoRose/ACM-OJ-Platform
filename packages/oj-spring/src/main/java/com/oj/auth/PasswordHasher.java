package com.oj.auth;

import org.springframework.security.crypto.bcrypt.BCryptPasswordEncoder;
import org.springframework.stereotype.Component;

/** 密码只存 bcrypt cost 12 摘要。 */
@Component
public class PasswordHasher {

    private final BCryptPasswordEncoder encoder = new BCryptPasswordEncoder(12);

    public String hash(String raw) {
        return encoder.encode(raw);
    }

    public boolean matches(String hash, String raw) {
        if (hash == null || hash.isEmpty()) {
            return false;
        }
        try {
            return encoder.matches(raw, hash);
        } catch (RuntimeException error) {
            return false;
        }
    }
}
