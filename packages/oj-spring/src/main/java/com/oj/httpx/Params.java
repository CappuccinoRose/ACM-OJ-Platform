package com.oj.httpx;

/** 查询参数与路径编号的手工解析，复刻 Go 对非法值的处理。 */
public final class Params {

    private Params() {
    }

    public static int page(String raw, int defaultValue) {
        if (raw == null || raw.isEmpty()) {
            return defaultValue;
        }
        Long value = parseLong(raw);
        if (value == null || value < 1 || value > Integer.MAX_VALUE) {
            return defaultValue;
        }
        return value.intValue();
    }

    public static int pageSize(String raw, int defaultValue, int max) {
        if (raw == null || raw.isEmpty()) {
            return defaultValue;
        }
        Long value = parseLong(raw);
        if (value == null || value < 1) {
            return defaultValue;
        }
        if (value > max) {
            return max;
        }
        return value.intValue();
    }

    public static Long parseLong(String raw) {
        if (!Times.isIntegerText(raw)) {
            return null;
        }
        try {
            return Long.parseLong(raw);
        } catch (NumberFormatException error) {
            return null;
        }
    }

    public static String trim(String value) {
        return value == null ? "" : value.trim();
    }

    /** 路径编号：非整数或小于 1 一律 10001。 */
    public static long requireId(String raw) {
        Long value = parseLong(raw);
        if (value == null || value < 1) {
            throw new ApiException(ErrorCodes.INVALID_PARAM);
        }
        return value;
    }
}
