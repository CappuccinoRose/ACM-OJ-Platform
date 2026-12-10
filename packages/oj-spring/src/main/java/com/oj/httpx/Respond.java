package com.oj.httpx;

import com.oj.config.TraceFilter;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;

/** 成功/失败信封的统一构造。 */
public final class Respond {

    private static final MediaType JSON_UTF8 = MediaType.parseMediaType("application/json;charset=UTF-8");

    private Respond() {
    }

    public static ResponseEntity<Envelope> ok(Object data) {
        return build(200, ErrorCodes.OK, "ok", data);
    }

    public static ResponseEntity<Envelope> accepted(Object data) {
        return build(202, ErrorCodes.OK, "accepted", data);
    }

    public static ResponseEntity<Envelope> nul() {
        return build(200, ErrorCodes.OK, "ok", null);
    }

    public static ResponseEntity<Envelope> error(int code) {
        return build(ErrorCodes.http(code), code, ErrorCodes.message(code), null);
    }

    public static ResponseEntity<Envelope> error(int code, Object data) {
        return build(ErrorCodes.http(code), code, ErrorCodes.message(code), data);
    }

    public static Envelope envelope(int code, String message, Object data) {
        return new Envelope(code, message, data, TraceFilter.current());
    }

    private static ResponseEntity<Envelope> build(int status, int code, String message, Object data) {
        return ResponseEntity.status(status)
                .contentType(JSON_UTF8)
                .body(new Envelope(code, message, data, TraceFilter.current()));
    }
}
