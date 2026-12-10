package com.oj.notify;

import java.nio.charset.StandardCharsets;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.data.redis.connection.RedisConnectionFactory;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.listener.PatternTopic;
import org.springframework.data.redis.listener.RedisMessageListenerContainer;
import org.springframework.web.socket.config.annotation.EnableWebSocket;
import org.springframework.web.socket.config.annotation.WebSocketConfigurer;
import org.springframework.web.socket.config.annotation.WebSocketHandlerRegistry;

/** WebSocket 端点与 Pub/Sub 扇出。 */
@Configuration
@EnableWebSocket
public class WsConfig implements WebSocketConfigurer {

    private static final String CHANNEL_PREFIX = "ws:submission:";

    private final WsHandler handler;
    private final WsHandshakeInterceptor interceptor;

    public WsConfig(WsHandler handler, WsHandshakeInterceptor interceptor) {
        this.handler = handler;
        this.interceptor = interceptor;
    }

    @Override
    public void registerWebSocketHandlers(WebSocketHandlerRegistry registry) {
        registry.addHandler(handler, "/api/v1/ws")
                .addInterceptors(interceptor)
                .setAllowedOrigins("*");
    }

    @Bean
    public RedisMessageListenerContainer wsListenerContainer(@Qualifier("pubsubTemplate") StringRedisTemplate pubsub,
                                                             WsHub hub) {
        RedisMessageListenerContainer container = new RedisMessageListenerContainer();
        RedisConnectionFactory factory = pubsub.getConnectionFactory();
        container.setConnectionFactory(factory);
        container.addMessageListener((message, pattern) -> {
            String channel = new String(message.getChannel(), StandardCharsets.UTF_8);
            if (!channel.startsWith(CHANNEL_PREFIX)) {
                return;
            }
            hub.deliver(channel.substring(CHANNEL_PREFIX.length()),
                    new String(message.getBody(), StandardCharsets.UTF_8));
        }, new PatternTopic("ws:submission:*"));
        return container;
    }
}
