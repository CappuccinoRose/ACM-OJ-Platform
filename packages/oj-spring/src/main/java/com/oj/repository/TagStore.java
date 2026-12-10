package com.oj.repository;

import java.util.List;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Repository;
import org.springframework.transaction.support.TransactionTemplate;

/** oj.tag 与 oj.problem_favorite 数据访问。 */
@Repository
public class TagStore {

    private final JdbcTemplate jdbc;
    private final TransactionTemplate transactions;

    public TagStore(JdbcTemplate jdbc, TransactionTemplate transactions) {
        this.jdbc = jdbc;
        this.transactions = transactions;
    }

    public List<Models.TagRow> list() {
        return jdbc.query("SELECT id, name, created_at FROM tag ORDER BY name ASC", (rs, index) -> {
            Models.TagRow tag = new Models.TagRow();
            tag.id = Rows.lng(rs, "id");
            tag.name = Rows.text(rs, "name");
            tag.createdAt = Rows.time(rs, "created_at");
            return tag;
        });
    }

    public long create(String name) {
        String sql = "INSERT INTO tag (name) VALUES (?)";
        org.springframework.jdbc.support.GeneratedKeyHolder keyHolder =
                new org.springframework.jdbc.support.GeneratedKeyHolder();
        try {
            jdbc.update(connection -> {
                java.sql.PreparedStatement statement =
                        connection.prepareStatement(sql, java.sql.Statement.RETURN_GENERATED_KEYS);
                statement.setString(1, name);
                return statement;
            }, keyHolder);
        } catch (DuplicateKeyException error) {
            throw RepositoryException.duplicate();
        }
        Number key = keyHolder.getKey();
        return key == null ? 0 : key.longValue();
    }

    public Models.TagRow get(long id) {
        List<Models.TagRow> rows = jdbc.query("SELECT id, name, created_at FROM tag WHERE id = ?",
                (rs, index) -> {
                    Models.TagRow tag = new Models.TagRow();
                    tag.id = Rows.lng(rs, "id");
                    tag.name = Rows.text(rs, "name");
                    tag.createdAt = Rows.time(rs, "created_at");
                    return tag;
                }, id);
        if (rows.isEmpty()) {
            throw RepositoryException.notFound();
        }
        return rows.get(0);
    }

    public void rename(long id, String name) {
        int affected;
        try {
            affected = jdbc.update("UPDATE tag SET name = ? WHERE id = ?", name, id);
        } catch (DuplicateKeyException error) {
            throw RepositoryException.duplicate();
        }
        if (affected == 0) {
            get(id);
        }
    }

    public void delete(long id) {
        transactions.executeWithoutResult(status -> {
            jdbc.update("DELETE FROM problem_tag WHERE tag_id = ?", id);
            int affected = jdbc.update("DELETE FROM tag WHERE id = ?", id);
            if (affected == 0) {
                throw RepositoryException.notFound();
            }
        });
    }

    public void addFavorite(long userId, long problemId) {
        jdbc.update("INSERT IGNORE INTO problem_favorite (user_id, problem_id) VALUES (?, ?)", userId, problemId);
    }

    public void removeFavorite(long userId, long problemId) {
        jdbc.update("DELETE FROM problem_favorite WHERE user_id = ? AND problem_id = ?", userId, problemId);
    }
}
