package com.oj.auth;

import com.oj.constants.Enums;
import com.oj.httpx.ErrorCodes;
import com.oj.httpx.ResponseWriter;
import com.oj.repository.Models;
import com.oj.repository.RepositoryException;
import com.oj.repository.UserStore;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.util.Set;
import java.util.regex.Pattern;
import org.springframework.stereotype.Component;
import org.springframework.web.servlet.HandlerInterceptor;

/** 每个请求都重新查库：用户不存在 20001、版本不符 20002、禁用 20004、无管理员 20005。 */
@Component
public class AuthInterceptor implements HandlerInterceptor {

    private static final Set<String> REQUIRED_PATHS = Set.of(
            "/api/v1/auth/logout",
            "/api/v1/users/me",
            "/api/v1/users/me/password",
            "/api/v1/users/me/favorites",
            "/api/v1/users/me/stats",
            "/api/v1/ws/ticket",
            "/api/v1/submissions"
    );

    private static final Pattern FAVORITE_PATH = Pattern.compile("^/api/v1/problems/[^/]+/favorite$");
    private static final Pattern SUBMISSION_PATH = Pattern.compile("^/api/v1/submissions/[^/]+$");
    private static final Pattern PROBLEM_DETAIL_PATH = Pattern.compile("^/api/v1/problems/[^/]+$");

    private final JwtManager tokens;
    private final UserStore users;
    private final ResponseWriter writer;

    public AuthInterceptor(JwtManager tokens, UserStore users, ResponseWriter writer) {
        this.tokens = tokens;
        this.users = users;
        this.writer = writer;
    }

    @Override
    public boolean preHandle(HttpServletRequest request, HttpServletResponse response, Object handler)
            throws Exception {
        String path = request.getRequestURI();
        if (!path.startsWith("/api/v1/") || "/api/v1/ws".equals(path)) {
            return true;
        }
        boolean adminPath = path.startsWith("/api/v1/admin/");
        boolean required = adminPath || REQUIRED_PATHS.contains(path)
                || FAVORITE_PATH.matcher(path).matches() || SUBMISSION_PATH.matcher(path).matches();
        boolean optional = "/api/v1/problems".equals(path)
                || PROBLEM_DETAIL_PATH.matcher(path).matches()
                || "/api/v1/tags".equals(path) || "/api/v1/stats/overview".equals(path);
        if (!required && !optional) {
            return true;
        }

        Models.UserRow user = resolve(request, response, required);
        if (user == null) {
            return !required;
        }
        if (adminPath && user.role != Enums.ROLE_ADMIN) {
            writer.error(response, ErrorCodes.ADMIN_REQUIRED, null);
            return false;
        }
        return true;
    }

    private Models.UserRow resolve(HttpServletRequest request, HttpServletResponse response, boolean required)
            throws Exception {
        String header = request.getHeader("Authorization");
        if (header == null || !header.startsWith("Bearer ")) {
            if (required) {
                writer.error(response, ErrorCodes.UNAUTHENTICATED, null);
            }
            return null;
        }
        String raw = header.substring(7).trim();
        JwtClaims claims = tokens.parse(raw, JwtManager.TYPE_ACCESS);
        if (claims == null) {
            if (required) {
                writer.error(response, ErrorCodes.UNAUTHENTICATED, null);
            }
            return null;
        }
        if (tokens.blacklisted(claims.jti())) {
            if (required) {
                writer.error(response, ErrorCodes.UNAUTHENTICATED, null);
            }
            return null;
        }
        Models.UserRow user;
        try {
            user = users.getById(claims.userId());
        } catch (RepositoryException error) {
            if (required) {
                writer.error(response, ErrorCodes.UNAUTHENTICATED, null);
            }
            return null;
        }
        if (user.tokenVersion != claims.tokenVersion()) {
            if (required) {
                writer.error(response, ErrorCodes.TOKEN_VERSION_STALE, null);
            }
            return null;
        }
        if (user.status == Enums.USER_DISABLED) {
            if (required) {
                writer.error(response, ErrorCodes.ACCOUNT_DISABLED, null);
            }
            return null;
        }
        request.setAttribute(AuthContext.USER_ATTRIBUTE, user);
        request.setAttribute(AuthContext.CLAIMS_ATTRIBUTE, claims);
        return user;
    }
}
