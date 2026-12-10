package com.oj.auth;

import com.oj.constants.Enums;
import com.oj.dto.Dto;
import com.oj.dto.DtoMapper;
import com.oj.httpx.ApiException;
import com.oj.httpx.ErrorCodes;
import com.oj.httpx.Times;
import com.oj.repository.Models;
import com.oj.repository.RepositoryException;
import com.oj.repository.UserStore;
import java.nio.charset.StandardCharsets;
import java.util.regex.Pattern;
import org.springframework.stereotype.Service;

/** 注册、登录、刷新、登出。 */
@Service
public class AuthService {

    private static final Pattern USERNAME_PATTERN = Pattern.compile("^[A-Za-z0-9_]{3,32}$");

    private final UserStore users;
    private final JwtManager tokens;
    private final PasswordHasher passwords;

    public AuthService(UserStore users, JwtManager tokens, PasswordHasher passwords) {
        this.users = users;
        this.tokens = tokens;
        this.passwords = passwords;
    }

    public Dto.UserProfile register(String username, String password) {
        String trimmed = username == null ? "" : username.trim();
        int passwordBytes = password == null ? 0 : password.getBytes(StandardCharsets.UTF_8).length;
        if (!USERNAME_PATTERN.matcher(trimmed).matches() || passwordBytes < 8 || passwordBytes > 64) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        String hash = passwords.hash(password);
        long id;
        try {
            id = users.create(trimmed, hash);
        } catch (RepositoryException error) {
            if (error.getKind() == RepositoryException.Kind.DUPLICATE) {
                throw new ApiException(ErrorCodes.NAME_EXISTS);
            }
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        Models.UserRow created;
        try {
            created = users.getById(id);
        } catch (RepositoryException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return DtoMapper.user(created);
    }

    public Dto.LoginResult login(String username, String password) {
        String trimmed = username == null ? "" : username.trim();
        int usernameBytes = trimmed.getBytes(StandardCharsets.UTF_8).length;
        int passwordBytes = password == null ? 0 : password.getBytes(StandardCharsets.UTF_8).length;
        if (usernameBytes == 0 || usernameBytes > 32 || passwordBytes == 0 || passwordBytes > 64) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        Models.UserRow user;
        try {
            user = users.getByUsername(trimmed);
        } catch (RepositoryException error) {
            throw new ApiException(ErrorCodes.BAD_CREDENTIALS);
        }
        if (!passwords.matches(user.passwordHash, password)) {
            throw new ApiException(ErrorCodes.BAD_CREDENTIALS);
        }
        if (user.status == Enums.USER_DISABLED) {
            throw new ApiException(ErrorCodes.ACCOUNT_DISABLED);
        }
        String access = tokens.issueAccess(user);
        String refresh = tokens.issueRefresh(user);
        users.touchLogin(user.id);
        return new Dto.LoginResult(access, refresh, tokens.accessTtlSeconds(),
                DtoMapper.user(user, Times.now()));
    }

    public Dto.AuthTokens refresh(String refreshToken) {
        if (refreshToken == null || refreshToken.getBytes(StandardCharsets.UTF_8).length < 16) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        JwtClaims claims = tokens.parse(refreshToken, JwtManager.TYPE_REFRESH);
        if (claims == null) {
            throw new ApiException(ErrorCodes.UNAUTHENTICATED);
        }
        Models.UserRow user;
        try {
            user = users.getById(claims.userId());
        } catch (RepositoryException error) {
            throw new ApiException(ErrorCodes.UNAUTHENTICATED);
        }
        if (user.tokenVersion != claims.tokenVersion()) {
            throw new ApiException(ErrorCodes.TOKEN_VERSION_STALE);
        }
        if (user.status == Enums.USER_DISABLED) {
            throw new ApiException(ErrorCodes.ACCOUNT_DISABLED);
        }
        return new Dto.AuthTokens(tokens.issueAccess(user), tokens.issueRefresh(user),
                tokens.accessTtlSeconds());
    }

    public void logout(JwtClaims claims) {
        if (claims == null) {
            throw new ApiException(ErrorCodes.UNAUTHENTICATED);
        }
        tokens.logout(claims);
    }
}
