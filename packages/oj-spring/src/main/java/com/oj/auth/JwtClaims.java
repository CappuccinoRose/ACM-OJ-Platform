package com.oj.auth;

/** 访问/刷新令牌载荷；对外只暴露契约内的声明。 */
public record JwtClaims(long userId, int role, long tokenVersion, String type, String jti, long expEpochSeconds) {
}
