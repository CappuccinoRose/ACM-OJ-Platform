package com.oj.problem;

import com.oj.auth.AuthContext;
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
import com.oj.httpx.Times;
import com.oj.repository.Models;
import com.oj.repository.ProblemStore;
import com.oj.repository.RepositoryException;
import com.oj.user.UserController;
import jakarta.servlet.http.HttpServletRequest;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/** 题目浏览与管理。 */
@RestController
@RequestMapping("/api/v1")
public class ProblemController {

    public static class ProblemUpsertRequest {
        public String title;
        public String difficulty;
        public String description;
        public OptionalString inputDesc;
        public OptionalString outputDesc;
        public OptionalString sampleInput;
        public OptionalString sampleOutput;
        public OptionalString hint;
        public Long timeLimitMs;
        public Long memoryLimitMb;
        public Long version;
    }

    public static class TestCaseItem {
        public Long caseNo;
        public String input;
        public String output;
    }

    public static class TestCaseRequest {
        public List<TestCaseItem> cases;
    }

    private final ProblemStore problems;
    private final JsonBodyReader reader;
    private final AppProperties properties;

    public ProblemController(ProblemStore problems, JsonBodyReader reader, AppProperties properties) {
        this.problems = problems;
        this.reader = reader;
        this.properties = properties;
    }

    @GetMapping("/problems")
    public ResponseEntity<Envelope> list(HttpServletRequest request) {
        int page = Params.page(request.getParameter("page"), 1);
        int pageSize = Params.pageSize(request.getParameter("pageSize"),
                properties.pageSizeDefault, properties.pageSizeMax);
        Models.ProblemListFilter filter = new Models.ProblemListFilter();
        filter.page = page;
        filter.pageSize = pageSize;

        Models.UserRow user = AuthContext.currentUser();
        boolean admin = false;
        if (user != null) {
            filter.userId = user.id;
            admin = user.role == Enums.ROLE_ADMIN;
        }
        filter.keyword = Params.trim(request.getParameter("keyword"));
        if (filter.keyword.getBytes(StandardCharsets.UTF_8).length > 100) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        String difficulty = request.getParameter("difficulty");
        if (difficulty != null && !difficulty.isEmpty()) {
            Integer value = Enums.difficultyDb(difficulty);
            if (value == null) {
                throw new ApiException(ErrorCodes.INVALID_PARAM);
            }
            filter.difficulty = value;
        }
        String tagId = request.getParameter("tagId");
        if (tagId != null && !tagId.isEmpty()) {
            Long value = Params.parseLong(tagId);
            if (value == null || value < 1) {
                throw new ApiException(ErrorCodes.INVALID_PARAM);
            }
            filter.tagId = value;
        }
        String status = request.getParameter("status");
        if (status != null && !status.isEmpty() && admin) {
            Integer value = Enums.problemStatusDb(status);
            if (value == null) {
                throw new ApiException(ErrorCodes.INVALID_PARAM);
            }
            filter.status = value;
        }

        Models.Page<Models.ProblemRow> result;
        try {
            result = problems.list(filter, admin);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        List<Dto.ProblemSummary> items = result.items.stream().map(DtoMapper::summary).toList();
        return Respond.ok(UserController.pageBody(page, pageSize, result.total, items));
    }

    @GetMapping("/problems/{id}")
    public ResponseEntity<Envelope> detail(@PathVariable("id") String rawId) {
        long id = Params.requireId(rawId);
        Models.UserRow user = AuthContext.currentUser();
        long userId = user == null ? 0 : user.id;
        boolean admin = user != null && user.role == Enums.ROLE_ADMIN;
        Models.ProblemRow problem;
        try {
            problem = problems.getWithFavorite(id, userId);
        } catch (RepositoryException error) {
            if (error.getKind() == RepositoryException.Kind.NOT_FOUND) {
                throw new ApiException(ErrorCodes.NOT_FOUND);
            }
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        if (!admin && problem.status != Enums.PROBLEM_PUBLISHED) {
            throw new ApiException(ErrorCodes.NOT_FOUND);
        }
        try {
            problem.tags = problems.loadTags(id);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        ResponseEntity.BodyBuilder builder = ResponseEntity.status(200)
                .contentType(MediaType.parseMediaType("application/json;charset=UTF-8"));
        if (admin && problem.status != Enums.PROBLEM_PUBLISHED) {
            builder.header("Cache-Control", "no-store");
        }
        return builder.body(Respond.envelope(0, "ok", DtoMapper.detail(problem)));
    }

    @PostMapping("/admin/problems")
    public ResponseEntity<Envelope> adminCreate(HttpServletRequest request) {
        Models.UserRow user = AuthContext.currentUser();
        ProblemUpsertRequest body = reader.read(request, ProblemUpsertRequest.class);
        Models.ProblemRow problem = build(body, null);
        problem.createdBy = user.id;
        long id;
        try {
            id = problems.create(problem);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        Models.ProblemRow created;
        try {
            created = problems.get(id);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        created.tags = new ArrayList<>();
        return Respond.ok(DtoMapper.detail(created));
    }

    @PutMapping("/admin/problems/{id}")
    public ResponseEntity<Envelope> adminUpdate(@PathVariable("id") String rawId,
                                                HttpServletRequest request) {
        long id = Params.requireId(rawId);
        ProblemUpsertRequest body = reader.read(request, ProblemUpsertRequest.class);
        if (body.version == null || body.version < 1) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        Models.ProblemRow existing;
        try {
            existing = problems.get(id);
        } catch (RepositoryException error) {
            if (error.getKind() == RepositoryException.Kind.NOT_FOUND) {
                throw new ApiException(ErrorCodes.NOT_FOUND);
            }
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        if (existing.version != body.version) {
            throw new ApiException(ErrorCodes.VERSION_CONFLICT);
        }
        Models.ProblemRow problem = build(body, existing);
        problem.id = id;
        problem.version = body.version;
        try {
            problems.update(problem);
        } catch (RepositoryException error) {
            if (error.getKind() == RepositoryException.Kind.STALE) {
                throw new ApiException(ErrorCodes.VERSION_CONFLICT);
            }
            if (error.getKind() == RepositoryException.Kind.NOT_FOUND) {
                throw new ApiException(ErrorCodes.NOT_FOUND);
            }
            throw new ApiException(ErrorCodes.INTERNAL);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        Models.ProblemRow updated;
        try {
            updated = problems.get(id);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        updated.tags = problems.loadTags(id);
        return Respond.ok(DtoMapper.detail(updated));
    }

    @PostMapping("/admin/problems/{id}/publish")
    public ResponseEntity<Envelope> publish(@PathVariable("id") String rawId) {
        long id = Params.requireId(rawId);
        Models.ProblemRow problem;
        try {
            problem = problems.get(id);
        } catch (RepositoryException error) {
            if (error.getKind() == RepositoryException.Kind.NOT_FOUND) {
                throw new ApiException(ErrorCodes.NOT_FOUND);
            }
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        List<String> missing = missingFields(problem);
        if (!missing.isEmpty()) {
            Map<String, Object> data = new LinkedHashMap<>();
            data.put("missingFields", missing);
            throw new ApiException(ErrorCodes.STATE_CONFLICT, data);
        }
        try {
            problems.setStatus(id, Enums.PROBLEM_PUBLISHED);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return Respond.nul();
    }

    @PostMapping("/admin/problems/{id}/unpublish")
    public ResponseEntity<Envelope> unpublish(@PathVariable("id") String rawId) {
        long id = Params.requireId(rawId);
        Models.ProblemRow problem;
        try {
            problem = problems.get(id);
        } catch (RepositoryException error) {
            if (error.getKind() == RepositoryException.Kind.NOT_FOUND) {
                throw new ApiException(ErrorCodes.NOT_FOUND);
            }
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        if (problem.status != Enums.PROBLEM_PUBLISHED) {
            throw new ApiException(ErrorCodes.STATE_CONFLICT);
        }
        try {
            problems.setStatus(id, Enums.PROBLEM_UNPUBLISHED);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return Respond.nul();
    }

    @DeleteMapping("/admin/problems/{id}")
    public ResponseEntity<Envelope> delete(@PathVariable("id") String rawId) {
        long id = Params.requireId(rawId);
        try {
            problems.softDelete(id);
        } catch (RepositoryException error) {
            if (error.getKind() == RepositoryException.Kind.NOT_FOUND) {
                throw new ApiException(ErrorCodes.NOT_FOUND);
            }
            throw new ApiException(ErrorCodes.INTERNAL);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return Respond.nul();
    }

    @PutMapping("/admin/problems/{id}/testcases")
    public ResponseEntity<Envelope> replaceTestCases(@PathVariable("id") String rawId,
                                                     HttpServletRequest request) {
        long id = Params.requireId(rawId);
        TestCaseRequest body = reader.read(request, TestCaseRequest.class);
        List<TestCaseItem> items = body.cases == null ? List.of() : body.cases;
        if (items.size() < 1 || items.size() > Enums.TEST_CASE_MAX_COUNT) {
            throw new ApiException(ErrorCodes.TEST_CASE_INVALID);
        }
        Set<Long> seen = new HashSet<>();
        List<Models.TestCaseInput> cases = new ArrayList<>(items.size());
        long totalBytes = 0;
        for (TestCaseItem item : items) {
            long caseNo = item.caseNo == null ? 0 : item.caseNo;
            if (caseNo < 1 || caseNo > Enums.TEST_CASE_MAX_COUNT || !seen.add(caseNo)) {
                throw new ApiException(ErrorCodes.TEST_CASE_INVALID);
            }
            int inputBytes = item.input == null ? 0 : item.input.getBytes(StandardCharsets.UTF_8).length;
            int outputBytes = item.output == null ? 0 : item.output.getBytes(StandardCharsets.UTF_8).length;
            if (inputBytes > Enums.TEST_CASE_ITEM_MAX_BYTES || outputBytes > Enums.TEST_CASE_ITEM_MAX_BYTES) {
                throw new ApiException(ErrorCodes.TEST_CASE_INVALID);
            }
            totalBytes += (long) inputBytes + outputBytes;
            Models.TestCaseInput input = new Models.TestCaseInput();
            input.caseNo = caseNo;
            input.input = item.input == null ? "" : item.input;
            input.output = item.output == null ? "" : item.output;
            cases.add(input);
        }
        if (totalBytes > Enums.TEST_CASE_TOTAL_MAX_BYTES) {
            throw new ApiException(ErrorCodes.TEST_CASE_INVALID);
        }
        Models.TestCaseMetaResult result;
        try {
            result = problems.replaceTestCases(id, cases, totalBytes);
        } catch (RepositoryException error) {
            if (error.getKind() == RepositoryException.Kind.NOT_FOUND) {
                throw new ApiException(ErrorCodes.NOT_FOUND);
            }
            throw new ApiException(ErrorCodes.INTERNAL);
        } catch (RuntimeException error) {
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return Respond.ok(new Dto.TestCaseMeta(result.caseVersion, result.caseCount, result.caseBytes,
                Times.format(result.updatedAt)));
    }

    @GetMapping("/admin/problems/{id}/testcases/meta")
    public ResponseEntity<Envelope> testCaseMeta(@PathVariable("id") String rawId) {
        long id = Params.requireId(rawId);
        Models.ProblemRow problem;
        try {
            problem = problems.get(id);
        } catch (RepositoryException error) {
            if (error.getKind() == RepositoryException.Kind.NOT_FOUND) {
                throw new ApiException(ErrorCodes.NOT_FOUND);
            }
            throw new ApiException(ErrorCodes.INTERNAL);
        }
        return Respond.ok(new Dto.TestCaseMeta(problem.caseVersion, problem.caseCount, problem.caseBytes,
                Times.format(problem.caseUpdatedAt)));
    }

    private Models.ProblemRow build(ProblemUpsertRequest request, Models.ProblemRow existing) {
        String title = request.title == null ? "" : request.title.trim();
        if (title.isEmpty() || title.codePointCount(0, title.length()) > 100) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        Integer difficulty = Enums.difficultyDb(request.difficulty);
        if (difficulty == null) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        String description = request.description == null ? "" : request.description;
        if (description.isEmpty()) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        Models.ProblemRow problem = existing != null ? existing : new Models.ProblemRow();
        problem.title = title;
        problem.difficulty = difficulty;
        problem.description = description;
        if (existing == null) {
            problem.timeLimitMs = 1000;
            problem.memoryLimitMb = 256;
        }
        if (request.inputDesc != null && request.inputDesc.set) {
            problem.inputDesc = request.inputDesc.value;
        }
        if (request.outputDesc != null && request.outputDesc.set) {
            problem.outputDesc = request.outputDesc.value;
        }
        if (request.sampleInput != null && request.sampleInput.set) {
            problem.sampleInput = request.sampleInput.value;
        }
        if (request.sampleOutput != null && request.sampleOutput.set) {
            problem.sampleOutput = request.sampleOutput.value;
        }
        if (request.hint != null && request.hint.set) {
            problem.hint = request.hint.value;
        }
        if (request.timeLimitMs != null) {
            if (request.timeLimitMs < 1) {
                throw new ApiException(ErrorCodes.INVALID_PARAM);
            }
            problem.timeLimitMs = request.timeLimitMs;
        }
        if (request.memoryLimitMb != null) {
            if (request.memoryLimitMb < 1) {
                throw new ApiException(ErrorCodes.INVALID_PARAM);
            }
            problem.memoryLimitMb = request.memoryLimitMb;
        }
        return problem;
    }

    private List<String> missingFields(Models.ProblemRow problem) {
        List<String> missing = new ArrayList<>();
        if (problem.title == null || problem.title.trim().isEmpty()) {
            missing.add("title");
        }
        if (problem.description == null || problem.description.trim().isEmpty()) {
            missing.add("description");
        }
        if (problem.inputDesc == null || problem.inputDesc.trim().isEmpty()) {
            missing.add("inputDesc");
        }
        if (problem.outputDesc == null || problem.outputDesc.trim().isEmpty()) {
            missing.add("outputDesc");
        }
        if (problem.sampleInput == null || problem.sampleInput.trim().isEmpty()) {
            missing.add("sampleInput");
        }
        if (problem.sampleOutput == null || problem.sampleOutput.trim().isEmpty()) {
            missing.add("sampleOutput");
        }
        if (problem.timeLimitMs < 1) {
            missing.add("timeLimitMs");
        }
        if (problem.memoryLimitMb < 1) {
            missing.add("memoryLimitMb");
        }
        if (problem.caseCount < 1) {
            missing.add("cases");
        }
        return missing;
    }
}
