package com.oj.repository;

import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;

/** 数据访问层模型；对外字段到下划线的转换只在这里发生。 */
public final class Models {

    private Models() {
    }

    public static class UserRow {
        public long id;
        public String username;
        public String passwordHash;
        public int role;
        public int status;
        public long tokenVersion;
        public long submitCount;
        public long solvedCount;
        public LocalDateTime lastLoginAt;
        public LocalDateTime createdAt;
        public LocalDateTime updatedAt;
    }

    public static class TagRow {
        public long id;
        public String name;
        public LocalDateTime createdAt;
    }

    public static class ProblemRow {
        public long id;
        public String title;
        public int difficulty;
        public String description;
        public String inputDesc;
        public String outputDesc;
        public String sampleInput;
        public String sampleOutput;
        public String hint;
        public long timeLimitMs;
        public long memoryLimitMb;
        public long caseVersion;
        public long caseCount;
        public long caseBytes;
        public LocalDateTime caseUpdatedAt;
        public int status;
        public long version;
        public long submitCount;
        public long acceptedCount;
        public boolean isDeleted;
        public long createdBy;
        public LocalDateTime createdAt;
        public LocalDateTime updatedAt;
        public List<TagRow> tags = new ArrayList<>();
        public boolean favorited;
    }

    public static class SubmissionRow {
        public long id;
        public String publicId;
        public long userId;
        public long problemId;
        public String problemTitle;
        public String language;
        public String code;
        public long codeLength;
        public int status;
        public long timeLimitMs;
        public long memoryLimitMb;
        public long caseVersion;
        public long caseCount;
        public Long judgeTimeMs;
        public Long judgeMemoryKb;
        public String errorMessage;
        public String detailJson;
        public String idempotencyKey;
        public LocalDateTime judgeStartedAt;
        public LocalDateTime judgeFinishedAt;
        public LocalDateTime createdAt;
    }

    public static class ProblemListFilter {
        public String keyword = "";
        public Integer difficulty;
        public Long tagId;
        public Integer status;
        public int page = 1;
        public int pageSize = 20;
        public long userId;
    }

    public static class SubmissionCursor {
        public LocalDateTime createdAt;
        public long id;
    }

    public static class SubmissionListFilter {
        public Long userId;
        public Long problemId;
        public Integer status;
        public String language;
        public LocalDateTime from;
        public LocalDateTime to;
        public SubmissionCursor cursor;
        public int pageSize;
    }

    public static class UserListFilter {
        public String keyword = "";
        public Integer status;
        public Integer role;
        public int page = 1;
        public int pageSize = 20;
    }

    public static class TestCaseInput {
        public long caseNo;
        public String input;
        public String output;
    }

    public static class OverviewStats {
        public long userCount;
        public long problemCount;
        public long submissionCount;
        public long acceptedSubmissionCount;
        public long easyCount;
        public long mediumCount;
        public long hardCount;
    }

    public static class TestCaseMetaResult {
        public long caseVersion;
        public long caseCount;
        public long caseBytes;
        public LocalDateTime updatedAt;
    }

    public static class Page<T> {
        public final List<T> items;
        public final long total;

        public Page(List<T> items, long total) {
            this.items = items;
            this.total = total;
        }
    }

    public static class SubmissionPage {
        public final List<SubmissionRow> items;
        public final SubmissionCursor next;

        public SubmissionPage(List<SubmissionRow> items, SubmissionCursor next) {
            this.items = items;
            this.next = next;
        }
    }
}
