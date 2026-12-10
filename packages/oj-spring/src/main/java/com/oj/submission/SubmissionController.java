package com.oj.submission;

import com.oj.auth.AuthContext;
import com.oj.config.TraceFilter;
import com.oj.httpx.Envelope;
import com.oj.httpx.JsonBodyReader;
import com.oj.httpx.QueryParameters;
import com.oj.httpx.Respond;
import com.oj.repository.Models;
import jakarta.servlet.http.HttpServletRequest;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/** 提交受理、详情、列表（含后台全量）。 */
@RestController
@RequestMapping("/api/v1")
public class SubmissionController {

    public static class SubmitRequest {
        public Long problemId;
        public String language;
        public String code;
        public String idempotencyKey;
    }

    private final SubmissionService service;
    private final JsonBodyReader reader;

    public SubmissionController(SubmissionService service, JsonBodyReader reader) {
        this.service = service;
        this.reader = reader;
    }

    @PostMapping("/submissions")
    public ResponseEntity<Envelope> create(HttpServletRequest request) {
        Models.UserRow user = AuthContext.currentUser();
        SubmitRequest body = reader.read(request, SubmitRequest.class);
        return Respond.accepted(service.create(user, body.problemId, body.language, body.code,
                body.idempotencyKey, TraceFilter.current()));
    }

    @GetMapping("/submissions")
    public ResponseEntity<Envelope> list(HttpServletRequest request) {
        Models.UserRow user = AuthContext.currentUser();
        return Respond.ok(service.list(user, new QueryParameters(request)));
    }

    @GetMapping("/admin/submissions")
    public ResponseEntity<Envelope> adminList(HttpServletRequest request) {
        Models.UserRow user = AuthContext.currentUser();
        return Respond.ok(service.list(user, new QueryParameters(request)));
    }

    @GetMapping("/submissions/{publicId}")
    public ResponseEntity<Envelope> detail(@PathVariable("publicId") String publicId) {
        Models.UserRow user = AuthContext.currentUser();
        return Respond.ok(service.detail(user, publicId));
    }
}
