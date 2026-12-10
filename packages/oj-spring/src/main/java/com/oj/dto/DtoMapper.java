package com.oj.dto;

import com.fasterxml.jackson.core.type.TypeReference;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.oj.constants.Enums;
import com.oj.httpx.Times;
import com.oj.repository.Models;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;

/** 数据模型到对外 DTO 的唯一映射点。 */
public final class DtoMapper {

    private static final ObjectMapper LENIENT = new ObjectMapper();

    private DtoMapper() {
    }

    public static Dto.UserProfile user(Models.UserRow row) {
        return user(row, row.lastLoginAt);
    }

    public static Dto.UserProfile user(Models.UserRow row, LocalDateTime lastLoginAt) {
        return new Dto.UserProfile(row.id, row.username, Enums.userRoleName(row.role),
                Enums.userStatusName(row.status), row.submitCount, row.solvedCount,
                Times.format(lastLoginAt), Times.format(row.createdAt));
    }

    public static Dto.Tag tag(Models.TagRow row) {
        return new Dto.Tag(row.id, row.name, Times.format(row.createdAt));
    }

    public static List<Dto.Tag> tags(List<Models.TagRow> rows) {
        List<Dto.Tag> tags = new ArrayList<>(rows.size());
        for (Models.TagRow row : rows) {
            tags.add(tag(row));
        }
        return tags;
    }

    public static Dto.ProblemSummary summary(Models.ProblemRow row) {
        double rate = 0.0;
        if (row.submitCount > 0) {
            rate = (double) row.acceptedCount / (double) row.submitCount;
        }
        return new Dto.ProblemSummary(row.id, row.title, Enums.difficultyName(row.difficulty),
                Enums.problemStatusName(row.status), tags(row.tags), row.submitCount, row.acceptedCount,
                rate, row.favorited, Times.format(row.updatedAt));
    }

    public static Dto.ProblemDetail detail(Models.ProblemRow row) {
        double rate = 0.0;
        if (row.submitCount > 0) {
            rate = (double) row.acceptedCount / (double) row.submitCount;
        }
        return new Dto.ProblemDetail(row.id, row.title, Enums.difficultyName(row.difficulty),
                Enums.problemStatusName(row.status), tags(row.tags), row.submitCount, row.acceptedCount,
                rate, row.favorited, Times.format(row.updatedAt), row.description, row.inputDesc,
                row.outputDesc, row.sampleInput, row.sampleOutput, row.hint, row.timeLimitMs,
                row.memoryLimitMb, row.version, Times.format(row.createdAt));
    }

    public static Dto.SubmissionSummary submissionSummary(Models.SubmissionRow row) {
        return new Dto.SubmissionSummary(row.publicId, row.problemId, row.problemTitle, row.language,
                Enums.submissionStatusName(row.status), row.judgeTimeMs, row.judgeMemoryKb,
                Times.format(row.createdAt));
    }

    public static Dto.SubmissionDetail submissionDetail(Models.SubmissionRow row, int judgeDetailMax) {
        String errorMessage = null;
        List<Dto.CaseResult> details = null;
        Boolean truncated = null;
        String judgeStartedAt = null;
        String judgeFinishedAt = null;
        if (Enums.isTerminalSubmission(row.status)) {
            errorMessage = row.errorMessage;
            judgeStartedAt = Times.format(row.judgeStartedAt);
            judgeFinishedAt = Times.format(row.judgeFinishedAt);
            if (row.detailJson != null && !row.detailJson.isEmpty()) {
                try {
                    List<Dto.CaseResult> parsed = LENIENT.readValue(row.detailJson,
                            new TypeReference<List<Dto.CaseResult>>() {
                            });
                    if (parsed.size() > judgeDetailMax) {
                        parsed = parsed.subList(0, judgeDetailMax);
                        truncated = Boolean.TRUE;
                    }
                    if (row.status != Enums.SUBMIT_COMPILE_ERROR && row.caseCount > parsed.size()) {
                        truncated = Boolean.TRUE;
                    }
                    if (!parsed.isEmpty()) {
                        details = parsed;
                    }
                } catch (Exception ignored) {
                    // 摘要不可解析时不输出 details，与 Go 行为一致。
                }
            }
        }
        return new Dto.SubmissionDetail(row.publicId, row.problemId, row.problemTitle, row.language,
                Enums.submissionStatusName(row.status), row.judgeTimeMs, row.judgeMemoryKb,
                Times.format(row.createdAt), row.code, row.codeLength, row.timeLimitMs, row.memoryLimitMb,
                row.caseVersion, row.caseCount, errorMessage, details, truncated,
                judgeStartedAt, judgeFinishedAt);
    }
}
