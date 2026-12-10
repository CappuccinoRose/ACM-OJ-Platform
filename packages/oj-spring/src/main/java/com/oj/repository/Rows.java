package com.oj.repository;

import java.sql.ResultSet;
import java.sql.SQLException;
import java.time.LocalDateTime;

/** ResultSet 取值辅助：DATETIME 以 LocalDateTime 读取，避免时区二次偏移。 */
final class Rows {

    private Rows() {
    }

    static long lng(ResultSet rs, String column) throws SQLException {
        return rs.getLong(column);
    }

    static Long boxedLong(ResultSet rs, String column) throws SQLException {
        Object value = rs.getObject(column);
        return value == null ? null : rs.getLong(column);
    }

    static int integer(ResultSet rs, String column) throws SQLException {
        return rs.getInt(column);
    }

    static String text(ResultSet rs, String column) throws SQLException {
        return rs.getString(column);
    }

    static LocalDateTime time(ResultSet rs, String column) throws SQLException {
        return rs.getObject(column, LocalDateTime.class);
    }
}
