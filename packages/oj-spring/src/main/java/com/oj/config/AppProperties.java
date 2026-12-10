package com.oj.config;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;

/** 运行期配置；口径与 design.md §3.6 一致，全部从环境变量读取。 */
@Component
public class AppProperties {

    @Value("${BACKEND_TARGET:spring}")
    public String owner;

    @Value("${JWT_SECRET:dev-only-change-me}")
    public String jwtSecret;

    @Value("${JWT_ACCESS_TTL:900}")
    public long jwtAccessTtl;

    @Value("${JWT_REFRESH_TTL:604800}")
    public long jwtRefreshTtl;

    @Value("${REDIS_ADDR:127.0.0.1:6379}")
    public String redisAddr;

    @Value("${REDIS_PASSWORD:}")
    public String redisPassword;

    @Value("${REDIS_DB_CACHE:0}")
    public int redisDbCache;

    @Value("${REDIS_DB_QUEUE:1}")
    public int redisDbQueue;

    @Value("${REDIS_DB_LIMIT:2}")
    public int redisDbLimit;

    @Value("${REDIS_DB_PUBSUB:3}")
    public int redisDbPubSub;

    @Value("${SNOWFLAKE_WORKER_ID:2}")
    public long snowflakeWorkerId;

    @Value("${PAGE_SIZE_DEFAULT:20}")
    public int pageSizeDefault;

    @Value("${PAGE_SIZE_MAX:100}")
    public int pageSizeMax;

    @Value("${JUDGE_DETAIL_MAX_ITEMS:50}")
    public int judgeDetailMax;

    @Value("${CODE_MAX_BYTES:65536}")
    public int codeMaxBytes;
}
