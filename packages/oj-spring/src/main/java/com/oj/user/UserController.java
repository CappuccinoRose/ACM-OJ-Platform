package com.oj.user;

import com.oj.auth.AuthContext;
import com.oj.auth.PasswordHasher;
import com.oj.config.AppProperties;
import com.oj.constants.Enums;
import com.oj.dto.Dto;
import com.oj.dto.DtoMapper;
import com.oj.httpx.ApiException;
import com.oj.httpx.Envelope;
import com.oj.httpx.ErrorCodes;
import com.oj.httpx.JsonBodyReader;
import com.oj.httpx.Params;
import com.oj.httpx.Respond;
import com.oj.repository.Models;
import com.oj.repository.RepositoryException;
import com.oj.repository.UserStore;
import jakarta.servlet.http.HttpServletRequest;
import java.nio.charset.StandardCharsets;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/** 当前用户、改密、统计与后台用户管理。 */
@RestController
@RequestMapping("/api/v1")
public class UserController {

    public static class ChangePasswordRequest {
        public String oldPassword;
        public String newPassword;
    }

    public static class UpdateStatusRequest {
        public String status;
    }

    private final UserStore users;
    private final PasswordHasher passwords;
    private final JsonBodyReader reader;
    private final AppProperties properties;

    public UserController(UserStore users, PasswordHasher passwords, JsonBodyReader reader,
                          AppProperties properties) {
        this.users = users;
        this.passwords = passwords;
        this.reader = reader;
        this.properties = properties;
    }

    @GetMapping("/users/me")
    public ResponseEntity<Envelope> me() {
        Models.UserRow user;
        try {
            user = users.getById(AuthContext.currentUser().id);
        } catch (RepositoryException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return Respond.ok(DtoMapper.user(user));
    }

    @PutMapping("/users/me/password")
    public ResponseEntity<Envelope> changePassword(HttpServletRequest request) {
        Models.UserRow user = AuthContext.currentUser();
        ChangePasswordRequest body = reader.read(request, ChangePasswordRequest.class);
        int newBytes = body.newPassword == null ? 0 : body.newPassword.getBytes(StandardCharsets.UTF_8).length;
        if (body.oldPassword == null || body.oldPassword.isEmpty() || newBytes < 8 || newBytes > 64) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        if (!passwords.matches(user.passwordHash, body.oldPassword)) {
            throw new ApiException(ErrorCodes.BAD_CREDENTIALS);
        }
        try {
            users.changePassword(user.id, passwords.hash(body.newPassword));
        } catch (RepositoryException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return Respond.nul();
    }

    @GetMapping("/users/me/stats")
    public ResponseEntity<Envelope> stats() {
        Models.UserRow user;
        try {
            user = users.getById(AuthContext.currentUser().id);
        } catch (RepositoryException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return Respond.ok(new Dto.UserStats(user.submitCount, user.solvedCount));
    }

    @GetMapping("/admin/users")
    public ResponseEntity<Envelope> adminList(HttpServletRequest request) {
        int page = Params.page(request.getParameter("page"), 1);
        int pageSize = Params.pageSize(request.getParameter("pageSize"),
                properties.pageSizeDefault, properties.pageSizeMax);
        Models.UserListFilter filter = new Models.UserListFilter();
        filter.page = page;
        filter.pageSize = pageSize;
        filter.keyword = Params.trim(request.getParameter("keyword"));
        if (filter.keyword.getBytes(StandardCharsets.UTF_8).length > 100) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        String status = request.getParameter("status");
        if (status != null && !status.isEmpty()) {
            Integer value = Enums.userStatusDb(status);
            if (value == null) {
                throw new ApiException(ErrorCodes.INVALID_PARAM);
            }
            filter.status = value;
        }
        String role = request.getParameter("role");
        if (role != null && !role.isEmpty()) {
            switch (role) {
                case "USER" -> filter.role = Enums.ROLE_USER;
                case "ADMIN" -> filter.role = Enums.ROLE_ADMIN;
                default -> throw new ApiException(ErrorCodes.INVALID_PARAM);
            }
        }
        Models.Page<Models.UserRow> result;
        try {
            result = users.list(filter);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        List<Dto.UserProfile> items = result.items.stream().map(DtoMapper::user).toList();
        return Respond.ok(pageBody(page, pageSize, result.total, items));
    }

    @PutMapping("/admin/users/{id}/status")
    public ResponseEntity<Envelope> adminUpdateStatus(@PathVariable("id") String rawId,
                                                      HttpServletRequest request) {
        Models.UserRow actor = AuthContext.currentUser();
        long id = Params.requireId(rawId);
        if (id == actor.id) {
            throw new ApiException(ErrorCodes.STATE_CONFLICT);
        }
        UpdateStatusRequest body = reader.read(request, UpdateStatusRequest.class);
        Integer status = Enums.userStatusDb(body.status);
        if (status == null) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        try {
            users.updateStatus(id, status);
        } catch (RepositoryException error) {
            if (error.getKind() == RepositoryException.Kind.NOT_FOUND) {
                throw new ApiException(ErrorCodes.NOT_FOUND);
            }
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return Respond.nul();
    }

    public static Map<String, Object> pageBody(int page, int pageSize, long total, Object items) {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("page", page);
        body.put("pageSize", pageSize);
        body.put("total", total);
        body.put("items", items);
        return body;
    }
}
