package com.oj.httpx;

import jakarta.servlet.http.HttpServletRequest;

/** 查询参数读取封装，便于服务层复用。 */
public final class QueryParameters {

    private final HttpServletRequest request;

    public QueryParameters(HttpServletRequest request) {
        this.request = request;
    }

    public String get(String name) {
        return request.getParameter(name);
    }
}
