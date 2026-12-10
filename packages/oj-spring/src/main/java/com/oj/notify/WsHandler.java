package com.oj.notify;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.oj.repository.SubmissionStore;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.ScheduledFuture;
import java.util.concurrent.TimeUnit;
import java.util.regex.Pattern;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Component;
import org.springframework.web.socket.CloseStatus;
import org.springframework.web.socket.TextMessage;
import org.springframework.web.socket.WebSocketSession;
import org.springframework.web.socket.handler.TextWebSocketHandler;

/** 订阅校验归属、30 秒心跳；只推送终态。 */
@Component
public class WsHandler extends TextWebSocketHandler {

    private static final Logger log = LoggerFactory.getLogger(WsHandler.class);
    private static final Pattern PUBLIC_ID_PATTERN = Pattern.compile("^[0-9A-HJKMNP-TV-Z]{26}$");
    private static final String PING = "{\"type\":\"ping\"}";

    private final WsHub hub;
    private final SubmissionStore submissions;
    private final ObjectMapper mapper = new ObjectMapper();
    private final ScheduledExecutorService scheduler = Executors.newScheduledThreadPool(1, runnable -> {
        Thread thread = new Thread(runnable, "ws-ping");
        thread.setDaemon(true);
        return thread;
    });
    private final Map<String, ScheduledFuture<?>> heartbeats = new ConcurrentHashMap<>();

    public WsHandler(WsHub hub, SubmissionStore submissions) {
        this.hub = hub;
        this.submissions = submissions;
    }

    @Override
    public void afterConnectionEstablished(WebSocketSession session) {
        hub.register(session);
        heartbeats.put(session.getId(), scheduler.scheduleAtFixedRate(() -> {
            try {
                synchronized (session) {
                    if (session.isOpen()) {
                        session.sendMessage(new TextMessage(PING));
                    }
                }
            } catch (Exception error) {
                close(session);
            }
        }, 30, 30, TimeUnit.SECONDS));
    }

    @Override
    protected void handleTextMessage(WebSocketSession session, TextMessage message) {
        JsonNode root;
        try {
            root = mapper.readTree(message.getPayload());
        } catch (Exception error) {
            return;
        }
        String type = root.path("type").asText("");
        if ("pong".equals(type)) {
            return;
        }
        if (!"subscribe".equals(type)) {
            return;
        }
        JsonNode publicIds = root.path("publicIds");
        if (!publicIds.isArray()) {
            return;
        }
        long userId = userIdOf(session);
        int count = 0;
        for (JsonNode node : publicIds) {
            if (count++ >= 100) {
                break;
            }
            String publicId = node.asText("");
            if (!PUBLIC_ID_PATTERN.matcher(publicId).matches()) {
                continue;
            }
            try {
                if (submissions.ownsSubmission(userId, publicId)) {
                    hub.subscribe(session, publicId);
                }
            } catch (Exception error) {
                log.warn("ws ownership check failed: user={} public_id={} err={}", userId, publicId,
                        error.toString());
            }
        }
    }

    @Override
    public void afterConnectionClosed(WebSocketSession session, CloseStatus status) {
        ScheduledFuture<?> heartbeat = heartbeats.remove(session.getId());
        if (heartbeat != null) {
            heartbeat.cancel(false);
        }
        hub.unregister(session);
    }

    private long userIdOf(WebSocketSession session) {
        Object value = session.getAttributes().get("userId");
        return value instanceof Long id ? id : 0L;
    }

    private void close(WebSocketSession session) {
        try {
            session.close();
        } catch (Exception ignored) {
            // 忽略关闭异常
        }
        ScheduledFuture<?> heartbeat = heartbeats.remove(session.getId());
        if (heartbeat != null) {
            heartbeat.cancel(false);
        }
        hub.unregister(session);
    }
}
