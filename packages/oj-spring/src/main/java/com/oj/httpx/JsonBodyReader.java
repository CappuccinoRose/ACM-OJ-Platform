package com.oj.httpx;

import com.fasterxml.jackson.databind.ObjectMapper;
import jakarta.servlet.http.HttpServletRequest;
import org.springframework.stereotype.Component;

/** 严格解码请求体：未知字段、尾随 JSON、格式错误一律 10001。 */
@Component
public class JsonBodyReader {

    private final ObjectMapper mapper;

    public JsonBodyReader(ObjectMapper mapper) {
        this.mapper = mapper;
    }

    public <T> T read(HttpServletRequest request, Class<T> type) {
        try {
            byte[] body = request.getInputStream().readAllBytes();
            return mapper.readValue(body, type);
        } catch (Exception error) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
    }
}
