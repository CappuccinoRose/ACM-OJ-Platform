package com.oj.httpx;

import java.time.LocalDateTime;
import java.time.OffsetDateTime;
import java.time.ZoneId;
import java.time.format.DateTimeFormatter;
import java.util.regex.Pattern;

/** 对外时间口径：RFC3339 带 +08:00、毫秒；游标使用 RFC3339Nano 形态。 */
public final class Times {

    public static final ZoneId ZONE = ZoneId.of("Asia/Shanghai");
    private static final DateTimeFormatter MILLIS =
            DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ss.SSSXXX");
    private static final DateTimeFormatter SECONDS =
            DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ss");
    private static final Pattern INTEGER_TEXT = Pattern.compile("^[+-]?\\d+$");

    private Times() {
    }

    public static LocalDateTime now() {
        return LocalDateTime.now(ZONE);
    }

    public static String format(LocalDateTime value) {
        if (value == null) {
            return null;
        }
        return OffsetDateTime.of(value, ZONE.getRules().getOffset(value)).format(MILLIS);
    }

    public static String formatNow() {
        return format(now());
    }

    /** RFC3339Nano：小数部分非零才出现，且去掉末尾 0。 */
    public static String formatNano(LocalDateTime value) {
        if (value == null) {
            return null;
        }
        OffsetDateTime offset = OffsetDateTime.of(value, ZONE.getRules().getOffset(value));
        StringBuilder builder = new StringBuilder(offset.format(SECONDS));
        int nano = value.getNano();
        if (nano != 0) {
            String fraction = String.format("%09d", nano);
            int end = fraction.length();
            while (end > 0 && fraction.charAt(end - 1) == '0') {
                end--;
            }
            builder.append('.').append(fraction, 0, end);
        }
        builder.append(offset.getOffset().getId());
        return builder.toString();
    }

    public static OffsetDateTime parseOffset(String raw) {
        if (raw == null || raw.isEmpty()) {
            return null;
        }
        try {
            return OffsetDateTime.parse(raw, DateTimeFormatter.ISO_OFFSET_DATE_TIME);
        } catch (RuntimeException error) {
            return null;
        }
    }

    public static LocalDateTime toLocal(String raw) {
        OffsetDateTime parsed = parseOffset(raw);
        if (parsed == null) {
            return null;
        }
        return parsed.atZoneSameInstant(ZONE).toLocalDateTime();
    }

    public static LocalDateTime toLocal(OffsetDateTime value) {
        return value.atZoneSameInstant(ZONE).toLocalDateTime();
    }

    /** 死信 failedAt：可解析则按 +08:00 毫秒重排，否则原样返回。 */
    public static String formatFailedAt(String raw) {
        if (raw == null || raw.trim().isEmpty()) {
            return raw == null ? "" : raw;
        }
        OffsetDateTime parsed = parseOffset(raw);
        if (parsed == null) {
            return raw;
        }
        return format(toLocal(parsed));
    }

    public static boolean isIntegerText(String raw) {
        return raw != null && INTEGER_TEXT.matcher(raw).matches();
    }
}
