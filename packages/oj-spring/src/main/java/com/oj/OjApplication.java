package com.oj;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.boot.autoconfigure.data.redis.RedisAutoConfiguration;

/**
 * SpringBoot DDD 单体入口。
 *
 * <p>模块边界固定为 user、problem、submission、judge、notify、statistic、auth，
 * 数据访问集中在 repository 与 queue；三套后端之间不互相引用源码。
 */
@SpringBootApplication(exclude = RedisAutoConfiguration.class)
public class OjApplication {

    public static void main(String[] args) {
        SpringApplication.run(OjApplication.class, args);
    }
}
