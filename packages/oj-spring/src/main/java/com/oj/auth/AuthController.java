package com.oj.auth;

import com.oj.dto.Dto;
import com.oj.httpx.Envelope;
import com.oj.httpx.JsonBodyReader;
import com.oj.httpx.Respond;
import jakarta.servlet.http.HttpServletRequest;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/** auth 模块 4 个接口。 */
@RestController
@RequestMapping("/api/v1/auth")
public class AuthController {

    public static class RegisterRequest {
        public String username;
        public String password;
    }

    public static class LoginRequest {
        public String username;
        public String password;
    }

    public static class RefreshRequest {
        public String refreshToken;
    }

    private final AuthService service;
    private final JsonBodyReader reader;

    public AuthController(AuthService service, JsonBodyReader reader) {
        this.service = service;
        this.reader = reader;
    }

    @PostMapping("/register")
    public ResponseEntity<Envelope> register(HttpServletRequest request) {
        RegisterRequest body = reader.read(request, RegisterRequest.class);
        Dto.UserProfile profile = service.register(body.username, body.password);
        return Respond.ok(profile);
    }

    @PostMapping("/login")
    public ResponseEntity<Envelope> login(HttpServletRequest request) {
        LoginRequest body = reader.read(request, LoginRequest.class);
        return Respond.ok(service.login(body.username, body.password));
    }

    @PostMapping("/refresh")
    public ResponseEntity<Envelope> refresh(HttpServletRequest request) {
        RefreshRequest body = reader.read(request, RefreshRequest.class);
        return Respond.ok(service.refresh(body.refreshToken));
    }

    @PostMapping("/logout")
    public ResponseEntity<Envelope> logout() {
        service.logout(AuthContext.currentClaims());
        return Respond.nul();
    }
}
