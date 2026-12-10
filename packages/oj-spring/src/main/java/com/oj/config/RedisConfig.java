package com.oj.config;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.data.redis.connection.RedisPassword;
import org.springframework.data.redis.connection.RedisStandaloneConfiguration;
import org.springframework.data.redis.connection.lettuce.LettuceConnectionFactory;
import org.springframework.data.redis.core.StringRedisTemplate;

/** 四个 Redis 逻辑库分工固定：0 缓存、1 队列、2 限流、3 订阅。 */
@Configuration
public class RedisConfig {

    @Bean(name = "cacheTemplate")
    public StringRedisTemplate cacheTemplate(AppProperties properties) {
        return build(properties, properties.redisDbCache);
    }

    @Bean(name = "queueTemplate")
    public StringRedisTemplate queueTemplate(AppProperties properties) {
        return build(properties, properties.redisDbQueue);
    }

    @Bean(name = "limitTemplate")
    public StringRedisTemplate limitTemplate(AppProperties properties) {
        return build(properties, properties.redisDbLimit);
    }

    @Bean(name = "pubsubTemplate")
    public StringRedisTemplate pubsubTemplate(AppProperties properties) {
        return build(properties, properties.redisDbPubSub);
    }

    private StringRedisTemplate build(AppProperties properties, int database) {
        String address = properties.redisAddr;
        int separator = address.lastIndexOf(':');
        String host = separator > 0 ? address.substring(0, separator) : address;
        int port = separator > 0 ? Integer.parseInt(address.substring(separator + 1)) : 6379;

        RedisStandaloneConfiguration configuration = new RedisStandaloneConfiguration(host, port);
        configuration.setDatabase(database);
        if (properties.redisPassword != null && !properties.redisPassword.isEmpty()) {
            configuration.setPassword(RedisPassword.of(properties.redisPassword));
        }
        LettuceConnectionFactory factory = new LettuceConnectionFactory(configuration);
        factory.afterPropertiesSet();
        StringRedisTemplate template = new StringRedisTemplate(factory);
        template.afterPropertiesSet();
        return template;
    }
}
