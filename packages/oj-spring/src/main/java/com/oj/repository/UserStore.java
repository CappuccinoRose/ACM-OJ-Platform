package com.oj.repository;

import java.util.ArrayList;
import java.util.List;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Repository;
import org.springframework.transaction.support.TransactionTemplate;

/** oj.user 数据访问。 */
@Repository
public class UserStore {

    private static final String COLUMNS = "id, username, password_hash, role, status, token_version, "
            + "submit_count, solved_count, last_login_at, created_at, updated_at";

    private static final RowMapper<Models.UserRow> MAPPER = (rs, index) -> {
        Models.UserRow row = new Models.UserRow();
        row.id = Rows.lng(rs, "id");
        row.username = Rows.text(rs, "username");
        row.passwordHash = Rows.text(rs, "password_hash");
        row.role = Rows.integer(rs, "role");
        row.status = Rows.integer(rs, "status");
        row.tokenVersion = Rows.lng(rs, "token_version");
        row.submitCount = Rows.lng(rs, "submit_count");
        row.solvedCount = Rows.lng(rs, "solved_count");
        row.lastLoginAt = Rows.time(rs, "last_login_at");
        row.createdAt = Rows.time(rs, "created_at");
        row.updatedAt = Rows.time(rs, "updated_at");
        return row;
    };

    private final JdbcTemplate jdbc;
    private final TransactionTemplate transactions;

    public UserStore(JdbcTemplate jdbc, TransactionTemplate transactions) {
        this.jdbc = jdbc;
        this.transactions = transactions;
    }

    public long create(String username, String passwordHash) {
        String sql = "INSERT INTO user (username, password_hash, role, status, token_version) "
                + "VALUES (?, ?, 0, 1, 1)";
        org.springframework.jdbc.support.GeneratedKeyHolder keyHolder =
                new org.springframework.jdbc.support.GeneratedKeyHolder();
        try {
            jdbc.update(connection -> {
                java.sql.PreparedStatement statement =
                        connection.prepareStatement(sql, java.sql.Statement.RETURN_GENERATED_KEYS);
                statement.setString(1, username);
                statement.setString(2, passwordHash);
                return statement;
            }, keyHolder);
        } catch (DuplicateKeyException error) {
            throw RepositoryException.duplicate();
        }
        Number key = keyHolder.getKey();
        return key == null ? 0 : key.longValue();
    }

    public Models.UserRow getByUsername(String username) {
        List<Models.UserRow> rows = jdbc.query(
                "SELECT " + COLUMNS + " FROM user WHERE username = ? LIMIT 1", MAPPER, username);
        if (rows.isEmpty()) {
            throw RepositoryException.notFound();
        }
        return rows.get(0);
    }

    public Models.UserRow getById(long id) {
        List<Models.UserRow> rows = jdbc.query(
                "SELECT " + COLUMNS + " FROM user WHERE id = ? LIMIT 1", MAPPER, id);
        if (rows.isEmpty()) {
            throw RepositoryException.notFound();
        }
        return rows.get(0);
    }

    public void touchLogin(long id) {
        jdbc.update("UPDATE user SET last_login_at = CURRENT_TIMESTAMP(3) WHERE id = ?", id);
    }

    public void changePassword(long id, String passwordHash) {
        transactions.executeWithoutResult(status -> {
            int affected = jdbc.update(
                    "UPDATE user SET password_hash = ?, token_version = token_version + 1 WHERE id = ?",
                    passwordHash, id);
            if (affected == 0) {
                throw RepositoryException.notFound();
            }
        });
    }

    public void updateStatus(long id, int userStatus) {
        transactions.executeWithoutResult(status -> {
            int affected = jdbc.update(
                    "UPDATE user SET status = ?, token_version = token_version + 1 WHERE id = ?",
                    userStatus, id);
            if (affected == 0) {
                throw RepositoryException.notFound();
            }
        });
    }

    public Models.Page<Models.UserRow> list(Models.UserListFilter filter) {
        List<String> conditions = new ArrayList<>();
        List<Object> arguments = new ArrayList<>();
        conditions.add("1 = 1");
        if (filter.keyword != null && !filter.keyword.isEmpty()) {
            conditions.add("username LIKE ?");
            arguments.add("%" + filter.keyword + "%");
        }
        if (filter.status != null) {
            conditions.add("status = ?");
            arguments.add(filter.status);
        }
        if (filter.role != null) {
            conditions.add("role = ?");
            arguments.add(filter.role);
        }
        String where = String.join(" AND ", conditions);
        Long total = jdbc.queryForObject("SELECT COUNT(*) FROM user WHERE " + where, Long.class, arguments.toArray());

        List<Object> pageArguments = new ArrayList<>(arguments);
        pageArguments.add(filter.pageSize);
        pageArguments.add((long) (filter.page - 1) * filter.pageSize);
        List<Models.UserRow> rows = jdbc.query(
                "SELECT " + COLUMNS + " FROM user WHERE " + where + " ORDER BY id DESC LIMIT ? OFFSET ?",
                MAPPER, pageArguments.toArray());
        return new Models.Page<>(rows, total == null ? 0 : total);
    }
}
