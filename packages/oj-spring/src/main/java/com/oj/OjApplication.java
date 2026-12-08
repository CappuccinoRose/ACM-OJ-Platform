package com.oj;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;

/**
 * SpringBoot DDD 单体入口骨架。
 *
 * <p>模块边界固定为 user、problem、submission、judge、notify、statistic、auth，
 * 数据访问集中在 repository 与 queue；三套后端之间不互相引用源码。
 * 34 个接口在 M4 按 openapi.yaml 实现，此处不提前定义业务路由。
 */
@SpringBootApplication
public class OjApplication {

    public static void main(String[] args) {
        SpringApplication.run(OjApplication.class, args);
    }
}
