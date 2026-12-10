package com.oj.httpx;

/** 业务异常；data 用于 retryAfterMs、missingFields 等补充信息。 */
public class ApiException extends RuntimeException {

    private final int code;
    private final Object data;

    public ApiException(int code) {
        this(code, null);
    }

    public ApiException(int code, Object data) {
        super(ErrorCodes.message(code));
        this.code = code;
        this.data = data;
    }

    public int getCode() {
        return code;
    }

    public Object getData() {
        return data;
    }
}
