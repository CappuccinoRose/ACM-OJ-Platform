package com.oj.config;

import com.fasterxml.jackson.core.JsonProcessingException;
import com.oj.httpx.ApiException;
import com.oj.httpx.Envelope;
import com.oj.httpx.ErrorCodes;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.http.converter.HttpMessageNotReadableException;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RestControllerAdvice;

/** 未预期异常统一按 90001；JSON 解析异常统一按 10001。 */
@RestControllerAdvice
public class GlobalExceptionHandler {

    private static final Logger log = LoggerFactory.getLogger(GlobalExceptionHandler.class);
    private static final MediaType JSON_UTF8 = MediaType.parseMediaType("application/json;charset=UTF-8");

    @ExceptionHandler(ApiException.class)
    public ResponseEntity<Envelope> handleApi(ApiException error) {
        return ResponseEntity.status(ErrorCodes.http(error.getCode()))
                .contentType(JSON_UTF8)
                .body(new Envelope(error.getCode(), ErrorCodes.message(error.getCode()), error.getData(),
                        TraceFilter.current()));
    }

    @ExceptionHandler({JsonProcessingException.class, HttpMessageNotReadableException.class})
    public ResponseEntity<Envelope> handleJson(Exception error) {
        return failure(ErrorCodes.INVALID_PARAM);
    }

    @ExceptionHandler(Throwable.class)
    public ResponseEntity<Envelope> handleOther(Throwable error) {
        log.error("unexpected error", error);
        return failure(ErrorCodes.INTERNAL);
    }

    private ResponseEntity<Envelope> failure(int code) {
        return ResponseEntity.status(ErrorCodes.http(code))
                .contentType(JSON_UTF8)
                .body(new Envelope(code, ErrorCodes.message(code), null, TraceFilter.current()));
    }
}
