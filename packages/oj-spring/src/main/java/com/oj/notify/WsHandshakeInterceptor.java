package com.oj.notify;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.oj.config.TraceFilter;
import com.oj.constants.Enums;
import com.oj.httpx.Envelope;
import com.oj.httpx.ErrorCodes;
import com.oj.repository.Models;
import com.oj.repository.RepositoryException;
import com.oj.repository.UserStore;
import java.net.URLDecoder;
import java.nio.charset.StandardCharsets;
import java.util.Map;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.server.ServerHttpRequest;
import org.springframework.http.server.ServerHttpResponse;
import org.springframework.stereotype.Component;
import org.springframework.web.socket.WebSocketHandler;
import org.springframework.web.socket.server.HandshakeInterceptor;

/** 握手前消费一次性票据并校验用户状态，失败仍返回统一信封。 */
@Component
public class WsHandshakeInterceptor implements HandshakeInterceptor {

    private final TicketStore tickets;
    private final UserStore users;
    private final ObjectMapper mapper;

    public WsHandshakeInterceptor(TicketStore tickets, UserStore users, ObjectMapper mapper) {
        this.tickets = tickets;
        this.users = users;
        this.mapper = mapper;
    }

    @Override
    public boolean beforeHandshake(ServerHttpRequest request, ServerHttpResponse response,
                                   WebSocketHandler wsHandler, Map<String, Object> attributes) throws Exception {
        String ticket = queryParameter(request, "ticket");
        Long userId = tickets.consume(ticket);
        if (userId == null) {
            return reject(response, ErrorCodes.UNAUTHENTICATED);
        }
        Models.UserRow user;
        try {
            user = users.getById(userId);
        } catch (RepositoryException error) {
            return reject(response, ErrorCodes.UNAUTHENTICATED);
        }
        if (user.status == Enums.USER_DISABLED) {
            return reject(response, ErrorCodes.ACCOUNT_DISABLED);
        }
        attributes.put("userId", userId);
        return true;
    }

    @Override
    public void afterHandshake(ServerHttpRequest request, ServerHttpResponse response,
                               WebSocketHandler wsHandler, Exception exception) {
        // 无需处理
    }

    private boolean reject(ServerHttpResponse response, int code) throws Exception {
        response.setStatusCode(HttpStatus.valueOf(ErrorCodes.http(code)));
        response.getHeaders().setContentType(MediaType.parseMediaType("application/json;charset=UTF-8"));
        Envelope envelope = new Envelope(code, ErrorCodes.message(code), null, TraceFilter.current());
        response.getBody().write(mapper.writeValueAsBytes(envelope));
        return false;
    }

    private static String queryParameter(ServerHttpRequest request, String name) {
        String query = request.getURI().getRawQuery();
        if (query == null) {
            return null;
        }
        for (String pair : query.split("&")) {
            int separator = pair.indexOf('=');
            if (separator <= 0) {
                continue;
            }
            if (name.equals(pair.substring(0, separator))) {
                return URLDecoder.decode(pair.substring(separator + 1), StandardCharsets.UTF_8);
            }
        }
        return null;
    }
}
