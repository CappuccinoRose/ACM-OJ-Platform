package com.oj.httpx;

/** 统一响应信封；字段顺序固定为 code、message、data、traceId。 */
public record Envelope(int code, String message, Object data, String traceId) {
}
