package com.oj.submission;

import com.oj.config.AppProperties;
import com.oj.constants.Enums;
import com.oj.dto.Dto;
import com.oj.dto.DtoMapper;
import com.oj.httpx.ApiException;
import com.oj.httpx.ErrorCodes;
import com.oj.httpx.Params;
import com.oj.httpx.Times;
import com.oj.idgen.Snowflake;
import com.oj.idgen.Ulid;
import com.oj.repository.Models;
import com.oj.repository.ProblemStore;
import com.oj.repository.RepositoryException;
import com.oj.repository.SubmissionStore;
import com.oj.queue.SubmitRateLimiter;
import com.oj.queue.TaskMessage;
import com.oj.queue.TaskPublisher;
import java.nio.charset.StandardCharsets;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Service;

/** 提交受理、详情与列表；校验顺序与 Go 逐个对齐。 */
@Service
public class SubmissionService {

    private static final Logger log = LoggerFactory.getLogger(SubmissionService.class);

    private final SubmissionStore submissions;
    private final ProblemStore problems;
    private final TaskPublisher publisher;
    private final SubmitRateLimiter limiter;
    private final Snowflake snowflake;
    private final AppProperties properties;

    public SubmissionService(SubmissionStore submissions, ProblemStore problems, TaskPublisher publisher,
                             SubmitRateLimiter limiter, Snowflake snowflake, AppProperties properties) {
        this.submissions = submissions;
        this.problems = problems;
        this.publisher = publisher;
        this.limiter = limiter;
        this.snowflake = snowflake;
        this.properties = properties;
    }

    public Dto.SubmissionAccepted create(Models.UserRow user, Long problemIdInput, String language,
                                         String codeInput, String idempotencyKey, String traceId) {
        String key = Params.trim(idempotencyKey);
        if (key.isEmpty() || key.getBytes(StandardCharsets.UTF_8).length > 64) {
            throw new ApiException(ErrorCodes.IDEMPOTENCY_MISSING);
        }
        long problemId = problemIdInput == null ? 0 : problemIdInput;
        String code = codeInput == null ? "" : codeInput;
        if (problemId < 1 || code.isEmpty()) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        if (code.getBytes(StandardCharsets.UTF_8).length > properties.codeMaxBytes) {
            throw new ApiException(ErrorCodes.CODE_TOO_LONG);
        }
        if (!Enums.validLanguage(language)) {
            throw new ApiException(ErrorCodes.UNSUPPORTED_LANGUAGE);
        }

        Models.SubmissionRow existing = null;
        try {
            existing = submissions.findByIdempotencyKey(key);
        } catch (RepositoryException error) {
            if (error.getKind() != RepositoryException.Kind.NOT_FOUND) {
                throw new ApiException(ErrorCodes.INTERNAL);
            }
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        if (existing != null) {
            return replay(user, existing);
        }

        long[] limit;
        try {
            limit = limiter.allow(user.id);
        } catch (RuntimeException error) {
            log.warn("submit rate limit unavailable: user={} err={}", user.id, error.toString());
            limit = null;
        }
        if (limit != null && limit[0] != 1) {
            Map<String, Object> data = new LinkedHashMap<>();
            data.put("retryAfterMs", limit[1]);
            throw new ApiException(ErrorCodes.TOO_MANY_REQUESTS, data);
        }

        Models.ProblemRow problem;
        try {
            problem = problems.get(problemId);
        } catch (RepositoryException error) {
            if (error.getKind() == RepositoryException.Kind.NOT_FOUND) {
                throw new ApiException(ErrorCodes.NOT_FOUND);
            }
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        if (problem.status != Enums.PROBLEM_PUBLISHED) {
            throw new ApiException(ErrorCodes.STATE_CONFLICT);
        }

        long internalId;
        try {
            internalId = snowflake.next();
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        String publicId = Ulid.next();
        LocalDateTime createdAt = Times.now();
        Models.SubmissionRow row = new Models.SubmissionRow();
        row.id = internalId;
        row.publicId = publicId;
        row.userId = user.id;
        row.problemId = problem.id;
        row.problemTitle = problem.title;
        row.language = language;
        row.code = code;
        row.codeLength = code.codePointCount(0, code.length());
        row.status = Enums.SUBMIT_PENDING;
        row.timeLimitMs = problem.timeLimitMs;
        row.memoryLimitMb = problem.memoryLimitMb;
        row.caseVersion = problem.caseVersion;
        row.caseCount = problem.caseCount;
        row.idempotencyKey = key;
        row.createdAt = createdAt;

        try {
            submissions.create(row);
        } catch (RepositoryException error) {
            if (error.getKind() == RepositoryException.Kind.DUPLICATE) {
                Models.SubmissionRow existingRow = null;
                try {
                    existingRow = submissions.findByIdempotencyKey(key);
                } catch (RuntimeException ignored) {
                    // 落到内部错误
                }
                if (existingRow != null) {
                    return replay(user, existingRow);
                }
            }
            log.warn("create submission failed: user={} problem={} err={}", user.id, problemId,
                    error.toString());
            throw new ApiException(ErrorCodes.INTERNAL);
        } catch (RuntimeException error) {
            log.warn("create submission failed: user={} problem={} err={}", user.id, problemId,
                    error.toString());
            throw new ApiException(ErrorCodes.INTERNAL);
        }

        publish(row, traceId);
        return new Dto.SubmissionAccepted(row.publicId, Enums.submissionStatusName(row.status),
                Times.format(row.createdAt));
    }

    private Dto.SubmissionAccepted replay(Models.UserRow user, Models.SubmissionRow existing) {
        if (existing.userId != user.id) {
            throw new ApiException(ErrorCodes.IDEM_OWNED_BY_OTHER);
        }
        return new Dto.SubmissionAccepted(existing.publicId, Enums.submissionStatusName(existing.status),
                Times.format(existing.createdAt));
    }

    private void publish(Models.SubmissionRow row, String traceId) {
        TaskMessage message = new TaskMessage(1, row.id, row.publicId, row.problemId, row.userId,
                properties.owner, row.language, row.code, row.timeLimitMs, row.memoryLimitMb,
                row.caseVersion, row.caseCount, traceId, Times.formatNow());
        publisher.publish(message);
    }

    public Dto.SubmissionDetail detail(Models.UserRow user, String publicId) {
        Models.SubmissionRow row;
        try {
            row = submissions.getByPublicId(publicId);
        } catch (RepositoryException error) {
            if (error.getKind() == RepositoryException.Kind.NOT_FOUND) {
                throw new ApiException(ErrorCodes.NOT_FOUND);
            }
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        if (row.userId != user.id && user.role != Enums.ROLE_ADMIN) {
            throw new ApiException(ErrorCodes.NOT_FOUND);
        }
        if (row.userId != user.id) {
            log.info("audit admin_submission_view actor={} target_user={} public_id={}",
                    user.id, row.userId, publicId);
        }
        return DtoMapper.submissionDetail(row, properties.judgeDetailMax);
    }

    public Map<String, Object> list(Models.UserRow user, com.oj.httpx.QueryParameters query) {
        Models.SubmissionListFilter filter = new Models.SubmissionListFilter();
        filter.pageSize = Params.pageSize(query.get("pageSize"),
                properties.pageSizeDefault, properties.pageSizeMax);
        boolean admin = user.role == Enums.ROLE_ADMIN;
        if (admin) {
            String raw = query.get("userId");
            if (raw != null && !raw.isEmpty()) {
                Long value = Params.parseLong(raw);
                if (value == null || value < 1) {
                    throw new ApiException(ErrorCodes.INVALID_PARAM);
                }
                filter.userId = value;
            }
        } else {
            filter.userId = user.id;
        }
        String problemId = query.get("problemId");
        if (problemId != null && !problemId.isEmpty()) {
            Long value = Params.parseLong(problemId);
            if (value == null || value < 1) {
                throw new ApiException(ErrorCodes.INVALID_PARAM);
            }
            filter.problemId = value;
        }
        String status = query.get("status");
        if (status != null && !status.isEmpty()) {
            Integer value = Enums.submissionStatusDb(status);
            if (value == null) {
                throw new ApiException(ErrorCodes.INVALID_PARAM);
            }
            filter.status = value;
        }
        String language = query.get("language");
        if (language != null && !language.isEmpty()) {
            if (!Enums.validLanguage(language)) {
                throw new ApiException(ErrorCodes.INVALID_PARAM);
            }
            filter.language = language;
        }
        String from = query.get("from");
        if (from != null && !from.isEmpty()) {
            LocalDateTime value = Times.toLocal(from);
            if (value == null) {
                throw new ApiException(ErrorCodes.INVALID_PARAM);
            }
            filter.from = value;
        }
        String to = query.get("to");
        if (to != null && !to.isEmpty()) {
            LocalDateTime value = Times.toLocal(to);
            if (value == null) {
                throw new ApiException(ErrorCodes.INVALID_PARAM);
            }
            filter.to = value;
        }
        String cursor = query.get("cursor");
        if (cursor != null && !cursor.isEmpty()) {
            filter.cursor = decodeCursor(cursor);
        }

        Models.SubmissionPage page;
        try {
            page = submissions.list(filter);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        List<Dto.SubmissionSummary> items = new ArrayList<>(page.items.size());
        for (Models.SubmissionRow row : page.items) {
            items.add(DtoMapper.submissionSummary(row));
        }
        String nextCursor = page.next == null ? null : encodeCursor(page.next);
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("items", items);
        body.put("nextCursor", nextCursor);
        return body;
    }

    private static String encodeCursor(Models.SubmissionCursor cursor) {
        String raw = Times.formatNano(cursor.createdAt) + "|" + cursor.id;
        return Base64.getUrlEncoder().withoutPadding().encodeToString(raw.getBytes(StandardCharsets.UTF_8));
    }

    private static Models.SubmissionCursor decodeCursor(String value) {
        if (value.indexOf('=') >= 0) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        byte[] decoded;
        try {
            decoded = Base64.getUrlDecoder().decode(value);
        } catch (IllegalArgumentException error) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        String text = new String(decoded, StandardCharsets.UTF_8);
        int separator = text.indexOf('|');
        if (separator < 0) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        String time = text.substring(0, separator);
        String idText = text.substring(separator + 1);
        LocalDateTime createdAt = Times.toLocal(time);
        Long id = Params.parseLong(idText);
        if (createdAt == null || id == null || id < 1) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        Models.SubmissionCursor cursor = new Models.SubmissionCursor();
        cursor.createdAt = createdAt;
        cursor.id = id;
        return cursor;
    }
}
