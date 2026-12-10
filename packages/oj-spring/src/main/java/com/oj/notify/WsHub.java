package com.oj.notify;

import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Component;
import org.springframework.web.socket.TextMessage;
import org.springframework.web.socket.WebSocketSession;

/** 本实例内连接与 publicId 订阅关系。 */
@Component
public class WsHub {

    private static final Logger log = LoggerFactory.getLogger(WsHub.class);

    private final Set<WebSocketSession> sessions = ConcurrentHashMap.newKeySet();
    private final Map<String, Set<WebSocketSession>> subscriptions = new ConcurrentHashMap<>();

    public void register(WebSocketSession session) {
        sessions.add(session);
    }

    public void unregister(WebSocketSession session) {
        sessions.remove(session);
        subscriptions.values().forEach(set -> set.remove(session));
        subscriptions.entrySet().removeIf(entry -> entry.getValue().isEmpty());
    }

    public void subscribe(WebSocketSession session, String publicId) {
        subscriptions.computeIfAbsent(publicId, key -> ConcurrentHashMap.newKeySet()).add(session);
    }

    public int count() {
        return sessions.size();
    }

    public void deliver(String publicId, String payload) {
        Set<WebSocketSession> targets = subscriptions.get(publicId);
        if (targets == null || targets.isEmpty()) {
            return;
        }
        for (WebSocketSession session : targets) {
            try {
                synchronized (session) {
                    if (session.isOpen()) {
                        session.sendMessage(new TextMessage(payload));
                    }
                }
            } catch (Exception error) {
                log.warn("ws deliver failed: public_id={} err={}", publicId, error.toString());
                unregister(session);
            }
        }
    }
}
