package com.oj.httpx;

import java.util.Map;

/** 业务码固定口径：HTTP 类别与可直接展示的中文文案，逐项对齐 constants.yaml。 */
public final class ErrorCodes {

    public static final int OK = 0;
    public static final int INVALID_PARAM = 10001;
    public static final int CODE_TOO_LONG = 10002;
    public static final int UNSUPPORTED_LANGUAGE = 10003;
    public static final int TOO_MANY_REQUESTS = 10004;
    public static final int IDEMPOTENCY_MISSING = 10005;
    public static final int TEST_CASE_INVALID = 10006;

    public static final int UNAUTHENTICATED = 20001;
    public static final int TOKEN_VERSION_STALE = 20002;
    public static final int BAD_CREDENTIALS = 20003;
    public static final int ACCOUNT_DISABLED = 20004;
    public static final int ADMIN_REQUIRED = 20005;

    public static final int NOT_FOUND = 30001;
    public static final int STATE_CONFLICT = 30002;
    public static final int VERSION_CONFLICT = 30003;
    public static final int IDEM_OWNED_BY_OTHER = 30004;
    public static final int NAME_EXISTS = 30005;

    public static final int JUDGE_UNAVAILABLE = 40001;
    public static final int INTERNAL = 90001;

    private static final Map<Integer, Integer> HTTP = Map.ofEntries(
            Map.entry(OK, 200),
            Map.entry(INVALID_PARAM, 400),
            Map.entry(CODE_TOO_LONG, 400),
            Map.entry(UNSUPPORTED_LANGUAGE, 400),
            Map.entry(TOO_MANY_REQUESTS, 429),
            Map.entry(IDEMPOTENCY_MISSING, 400),
            Map.entry(TEST_CASE_INVALID, 400),
            Map.entry(UNAUTHENTICATED, 401),
            Map.entry(TOKEN_VERSION_STALE, 401),
            Map.entry(BAD_CREDENTIALS, 401),
            Map.entry(ACCOUNT_DISABLED, 403),
            Map.entry(ADMIN_REQUIRED, 403),
            Map.entry(NOT_FOUND, 404),
            Map.entry(STATE_CONFLICT, 409),
            Map.entry(VERSION_CONFLICT, 409),
            Map.entry(IDEM_OWNED_BY_OTHER, 409),
            Map.entry(NAME_EXISTS, 409),
            Map.entry(JUDGE_UNAVAILABLE, 503),
            Map.entry(INTERNAL, 500)
    );

    private static final Map<Integer, String> MESSAGE = Map.ofEntries(
            Map.entry(OK, "ok"),
            Map.entry(INVALID_PARAM, "参数缺失或格式错误"),
            Map.entry(CODE_TOO_LONG, "代码超长"),
            Map.entry(UNSUPPORTED_LANGUAGE, "语言不支持"),
            Map.entry(TOO_MANY_REQUESTS, "请求过于频繁"),
            Map.entry(IDEMPOTENCY_MISSING, "幂等键缺失"),
            Map.entry(TEST_CASE_INVALID, "用例数量或体积不符合要求"),
            Map.entry(UNAUTHENTICATED, "未登录或令牌过期"),
            Map.entry(TOKEN_VERSION_STALE, "令牌版本失效"),
            Map.entry(BAD_CREDENTIALS, "用户名或密码错误"),
            Map.entry(ACCOUNT_DISABLED, "账号已禁用"),
            Map.entry(ADMIN_REQUIRED, "无管理员权限"),
            Map.entry(NOT_FOUND, "资源不存在"),
            Map.entry(STATE_CONFLICT, "状态不允许该操作"),
            Map.entry(VERSION_CONFLICT, "版本冲突"),
            Map.entry(IDEM_OWNED_BY_OTHER, "幂等键归属他人"),
            Map.entry(NAME_EXISTS, "名称已存在"),
            Map.entry(JUDGE_UNAVAILABLE, "判题服务暂不可用"),
            Map.entry(INTERNAL, "服务内部错误")
    );

    private ErrorCodes() {
    }

    public static int http(int code) {
        return HTTP.getOrDefault(code, 500);
    }

    public static String message(int code) {
        return MESSAGE.getOrDefault(code, MESSAGE.get(INTERNAL));
    }
}
