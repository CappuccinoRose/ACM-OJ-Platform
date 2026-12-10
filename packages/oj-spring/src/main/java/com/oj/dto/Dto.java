package com.oj.dto;

import com.fasterxml.jackson.annotation.JsonInclude;
import java.util.List;

/** 对外字段集合；字段顺序与 Go dto 一致。 */
public final class Dto {

    private Dto() {
    }

    public record UserProfile(long id, String username, String role, String status, long submitCount,
                              long solvedCount, String lastLoginAt, String createdAt) {
    }

    public record AuthTokens(String accessToken, String refreshToken, long expiresIn) {
    }

    public record LoginResult(String accessToken, String refreshToken, long expiresIn, UserProfile user) {
    }

    public record Tag(long id, String name, String createdAt) {
    }

    public record ProblemSummary(long id, String title, String difficulty, String status, List<Tag> tags,
                                 long submitCount, long acceptedCount, double acceptanceRate,
                                 boolean favorited, String updatedAt) {
    }

    public record ProblemDetail(long id, String title, String difficulty, String status, List<Tag> tags,
                                long submitCount, long acceptedCount, double acceptanceRate, boolean favorited,
                                String updatedAt, String description, String inputDesc, String outputDesc,
                                String sampleInput, String sampleOutput, String hint, long timeLimitMs,
                                long memoryLimitMb, long version, String createdAt) {
    }

    public record SubmissionAccepted(String publicId, String status, String createdAt) {
    }

    public record CaseResult(long caseNo, String status, long timeMs, long memoryKb) {
    }

    @JsonInclude(JsonInclude.Include.NON_NULL)
    public record SubmissionSummary(String publicId, long problemId, String problemTitle, String language,
                                    String status, Long judgeTimeMs, Long judgeMemoryKb, String createdAt) {
    }

    @JsonInclude(JsonInclude.Include.NON_NULL)
    public record SubmissionDetail(String publicId, long problemId, String problemTitle, String language,
                                   String status, Long judgeTimeMs, Long judgeMemoryKb, String createdAt,
                                   String code, long codeLength, long timeLimitMs, long memoryLimitMb,
                                   long caseVersion, long caseCount, String errorMessage,
                                   List<CaseResult> details, Boolean detailsTruncated,
                                   String judgeStartedAt, String judgeFinishedAt) {
    }

    public record UserStats(long submitCount, long solvedCount) {
    }

    public record TestCaseMeta(long caseVersion, long caseCount, long caseBytes, String updatedAt) {
    }

    public record Ticket(String ticket, long expiresIn) {
    }

    public record Health(String status, long queueBacklog, long pelOldestSeconds, long heartbeatMissing,
                         long dlqCount, String checkedAt) {
    }

    public record DlqEntry(String messageId, String owner, String stream, String reason, String failedAt) {
    }
}
