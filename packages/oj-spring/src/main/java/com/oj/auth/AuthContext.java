package com.oj.auth;

import com.oj.repository.Models;
import jakarta.servlet.http.HttpServletRequest;
import org.springframework.web.context.request.RequestContextHolder;
import org.springframework.web.context.request.ServletRequestAttributes;

/** 当前请求的登录用户与令牌载荷。 */
public final class AuthContext {

    public static final String USER_ATTRIBUTE = "ojCurrentUser";
    public static final String CLAIMS_ATTRIBUTE = "ojTokenClaims";

    private AuthContext() {
    }

    public static Models.UserRow currentUser() {
        HttpServletRequest request = request();
        if (request == null) {
            return null;
        }
        Object value = request.getAttribute(USER_ATTRIBUTE);
        return value instanceof Models.UserRow user ? user : null;
    }

    public static JwtClaims currentClaims() {
        HttpServletRequest request = request();
        if (request == null) {
            return null;
        }
        Object value = request.getAttribute(CLAIMS_ATTRIBUTE);
        return value instanceof JwtClaims claims ? claims : null;
    }

    public static Models.UserRow userOf(HttpServletRequest request) {
        Object value = request.getAttribute(USER_ATTRIBUTE);
        return value instanceof Models.UserRow user ? user : null;
    }

    private static HttpServletRequest request() {
        if (RequestContextHolder.getRequestAttributes() instanceof ServletRequestAttributes attributes) {
            return attributes.getRequest();
        }
        return null;
    }
}
