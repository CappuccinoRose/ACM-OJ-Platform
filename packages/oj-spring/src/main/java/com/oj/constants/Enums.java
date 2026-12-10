package com.oj.constants;

/** 对外枚举、限制与队列键；数值逐项对齐 constants.yaml 与 Go 实现。 */
public final class Enums {

    public static final int SUBMIT_PENDING = 0;
    public static final int SUBMIT_JUDGING = 1;
    public static final int SUBMIT_ACCEPTED = 2;
    public static final int SUBMIT_WRONG_ANSWER = 3;
    public static final int SUBMIT_TIME_LIMIT_EXCEEDED = 4;
    public static final int SUBMIT_MEMORY_LIMIT_EXCEEDED = 5;
    public static final int SUBMIT_RUNTIME_ERROR = 6;
    public static final int SUBMIT_COMPILE_ERROR = 7;

    public static final int PROBLEM_DRAFT = 0;
    public static final int PROBLEM_PUBLISHED = 1;
    public static final int PROBLEM_UNPUBLISHED = 2;

    public static final int ROLE_USER = 0;
    public static final int ROLE_ADMIN = 1;

    public static final int USER_ACTIVE = 1;
    public static final int USER_DISABLED = 2;

    public static final int DIFFICULTY_EASY = 1;
    public static final int DIFFICULTY_MEDIUM = 2;
    public static final int DIFFICULTY_HARD = 3;

    public static final int CODE_MAX_BYTES = 65536;
    public static final int TEST_CASE_MAX_COUNT = 100;
    public static final int TEST_CASE_ITEM_MAX_BYTES = 65536;
    public static final long TEST_CASE_TOTAL_MAX_BYTES = 8388608L;
    public static final int ERROR_MESSAGE_MAX_CHARS = 512;
    public static final int WS_TICKET_TTL_SECONDS = 60;

    private Enums() {
    }

    public static String submissionStatusName(int status) {
        return switch (status) {
            case SUBMIT_PENDING -> "PENDING";
            case SUBMIT_JUDGING -> "JUDGING";
            case SUBMIT_ACCEPTED -> "ACCEPTED";
            case SUBMIT_WRONG_ANSWER -> "WRONG_ANSWER";
            case SUBMIT_TIME_LIMIT_EXCEEDED -> "TIME_LIMIT_EXCEEDED";
            case SUBMIT_MEMORY_LIMIT_EXCEEDED -> "MEMORY_LIMIT_EXCEEDED";
            case SUBMIT_RUNTIME_ERROR -> "RUNTIME_ERROR";
            case SUBMIT_COMPILE_ERROR -> "COMPILE_ERROR";
            default -> "";
        };
    }

    public static Integer submissionStatusDb(String name) {
        return switch (name) {
            case "PENDING" -> SUBMIT_PENDING;
            case "JUDGING" -> SUBMIT_JUDGING;
            case "ACCEPTED" -> SUBMIT_ACCEPTED;
            case "WRONG_ANSWER" -> SUBMIT_WRONG_ANSWER;
            case "TIME_LIMIT_EXCEEDED" -> SUBMIT_TIME_LIMIT_EXCEEDED;
            case "MEMORY_LIMIT_EXCEEDED" -> SUBMIT_MEMORY_LIMIT_EXCEEDED;
            case "RUNTIME_ERROR" -> SUBMIT_RUNTIME_ERROR;
            case "COMPILE_ERROR" -> SUBMIT_COMPILE_ERROR;
            default -> null;
        };
    }

    public static boolean isTerminalSubmission(int status) {
        return status >= SUBMIT_ACCEPTED && status <= SUBMIT_COMPILE_ERROR;
    }

    public static String problemStatusName(int status) {
        return switch (status) {
            case PROBLEM_DRAFT -> "DRAFT";
            case PROBLEM_PUBLISHED -> "PUBLISHED";
            case PROBLEM_UNPUBLISHED -> "UNPUBLISHED";
            default -> "";
        };
    }

    public static Integer problemStatusDb(String name) {
        return switch (name) {
            case "DRAFT" -> PROBLEM_DRAFT;
            case "PUBLISHED" -> PROBLEM_PUBLISHED;
            case "UNPUBLISHED" -> PROBLEM_UNPUBLISHED;
            default -> null;
        };
    }

    public static String difficultyName(int value) {
        return switch (value) {
            case DIFFICULTY_EASY -> "EASY";
            case DIFFICULTY_MEDIUM -> "MEDIUM";
            case DIFFICULTY_HARD -> "HARD";
            default -> "";
        };
    }

    public static Integer difficultyDb(String name) {
        return switch (name) {
            case "EASY" -> DIFFICULTY_EASY;
            case "MEDIUM" -> DIFFICULTY_MEDIUM;
            case "HARD" -> DIFFICULTY_HARD;
            default -> null;
        };
    }

    public static String userRoleName(int role) {
        return role == ROLE_ADMIN ? "ADMIN" : "USER";
    }

    public static String userStatusName(int status) {
        return status == USER_DISABLED ? "DISABLED" : "ACTIVE";
    }

    public static Integer userStatusDb(String name) {
        return switch (name) {
            case "ACTIVE" -> USER_ACTIVE;
            case "DISABLED" -> USER_DISABLED;
            default -> null;
        };
    }

    public static boolean validLanguage(String language) {
        return "c".equals(language) || "cpp".equals(language) || "java".equals(language)
                || "python".equals(language) || "go".equals(language);
    }

    public static String taskStream(String owner) {
        return "judge:tasks:" + owner;
    }

    public static String resultStream(String owner) {
        return "judge:results:" + owner;
    }

    public static String resultGroup(String owner) {
        return "result-workers-" + owner;
    }

    public static String queuedSet(String owner) {
        return "judge:queued:" + owner;
    }

    public static String wsChannel(String publicId) {
        return "ws:submission:" + publicId;
    }
}
