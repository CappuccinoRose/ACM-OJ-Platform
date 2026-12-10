package com.oj.httpx;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.oj.config.TraceFilter;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import org.springframework.stereotype.Component;

/** 拦截器/握手阶段直接写失败信封。 */
@Component
public class ResponseWriter {

    private final ObjectMapper mapper;

    public ResponseWriter(ObjectMapper mapper) {
        this.mapper = mapper;
    }

    public void error(HttpServletResponse response, int code, Object data) throws IOException {
        response.setStatus(ErrorCodes.http(code));
        response.setContentType("application/json;charset=UTF-8");
        Envelope envelope = new Envelope(code, ErrorCodes.message(code), data, TraceFilter.current());
        mapper.writeValue(response.getOutputStream(), envelope);
    }
}
