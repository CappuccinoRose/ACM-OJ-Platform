package com.oj.repository;

import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Repository;
import org.springframework.transaction.support.TransactionTemplate;

/** oj.problem、oj.problem_tag 数据访问。 */
@Repository
public class ProblemStore {

    private static final String COLUMNS = "p.id, p.title, p.difficulty, p.description, p.input_desc, p.output_desc, "
            + "p.sample_input, p.sample_output, p.hint, p.time_limit_ms, p.memory_limit_mb, "
            + "p.case_version, p.case_count, p.case_bytes, p.case_updated_at, p.status, "
            + "p.version, p.submit_count, p.accepted_count, p.is_deleted, p.created_by, p.created_at, p.updated_at";

    private static final RowMapper<Models.ProblemRow> MAPPER = (rs, index) -> {
        Models.ProblemRow row = new Models.ProblemRow();
        row.id = Rows.lng(rs, "id");
        row.title = Rows.text(rs, "title");
        row.difficulty = Rows.integer(rs, "difficulty");
        row.description = Rows.text(rs, "description");
        row.inputDesc = Rows.text(rs, "input_desc");
        row.outputDesc = Rows.text(rs, "output_desc");
        row.sampleInput = Rows.text(rs, "sample_input");
        row.sampleOutput = Rows.text(rs, "sample_output");
        row.hint = Rows.text(rs, "hint");
        row.timeLimitMs = Rows.lng(rs, "time_limit_ms");
        row.memoryLimitMb = Rows.lng(rs, "memory_limit_mb");
        row.caseVersion = Rows.lng(rs, "case_version");
        row.caseCount = Rows.lng(rs, "case_count");
        row.caseBytes = Rows.lng(rs, "case_bytes");
        row.caseUpdatedAt = Rows.time(rs, "case_updated_at");
        row.status = Rows.integer(rs, "status");
        row.version = Rows.lng(rs, "version");
        row.submitCount = Rows.lng(rs, "submit_count");
        row.acceptedCount = Rows.lng(rs, "accepted_count");
        row.isDeleted = Rows.integer(rs, "is_deleted") != 0;
        row.createdBy = Rows.lng(rs, "created_by");
        row.createdAt = Rows.time(rs, "created_at");
        row.updatedAt = Rows.time(rs, "updated_at");
        row.favorited = Rows.integer(rs, "favorited") != 0;
        return row;
    };

    private final JdbcTemplate jdbc;
    private final TransactionTemplate transactions;

    public ProblemStore(JdbcTemplate jdbc, TransactionTemplate transactions) {
        this.jdbc = jdbc;
        this.transactions = transactions;
    }

    public Models.ProblemRow get(long id) {
        List<Models.ProblemRow> rows = jdbc.query(
                "SELECT " + COLUMNS + ", 0 AS favorited FROM problem p WHERE p.id = ? AND p.is_deleted = 0",
                MAPPER, id);
        if (rows.isEmpty()) {
            throw RepositoryException.notFound();
        }
        return rows.get(0);
    }

    public Models.ProblemRow getWithFavorite(long id, long userId) {
        List<Models.ProblemRow> rows = jdbc.query(
                "SELECT " + COLUMNS + ", EXISTS(SELECT 1 FROM problem_favorite f WHERE f.problem_id = p.id "
                        + "AND f.user_id = ?) AS favorited FROM problem p WHERE p.id = ? AND p.is_deleted = 0",
                MAPPER, userId, id);
        if (rows.isEmpty()) {
            throw RepositoryException.notFound();
        }
        return rows.get(0);
    }

    public Models.Page<Models.ProblemRow> list(Models.ProblemListFilter filter, boolean admin) {
        List<String> conditions = new ArrayList<>();
        List<Object> arguments = new ArrayList<>();
        conditions.add("p.is_deleted = 0");
        if (filter.keyword != null && !filter.keyword.isEmpty()) {
            conditions.add("p.title LIKE ?");
            arguments.add("%" + filter.keyword + "%");
        }
        if (filter.difficulty != null) {
            conditions.add("p.difficulty = ?");
            arguments.add(filter.difficulty);
        }
        if (filter.tagId != null) {
            conditions.add("EXISTS(SELECT 1 FROM problem_tag pt WHERE pt.problem_id = p.id AND pt.tag_id = ?)");
            arguments.add(filter.tagId);
        }
        if (admin && filter.status != null) {
            conditions.add("p.status = ?");
            arguments.add(filter.status);
        } else if (!admin) {
            conditions.add("p.status = 1");
        }
        String where = String.join(" AND ", conditions);
        Long total = jdbc.queryForObject("SELECT COUNT(*) FROM problem p WHERE " + where, Long.class,
                arguments.toArray());

        String favoritedExpression = "0";
        List<Object> queryArguments = new ArrayList<>();
        if (filter.userId > 0) {
            favoritedExpression = "EXISTS(SELECT 1 FROM problem_favorite f WHERE f.problem_id = p.id "
                    + "AND f.user_id = ?)";
            queryArguments.add(filter.userId);
        }
        queryArguments.addAll(arguments);
        queryArguments.add(filter.pageSize);
        queryArguments.add((long) (filter.page - 1) * filter.pageSize);
        List<Models.ProblemRow> rows = jdbc.query(
                "SELECT " + COLUMNS + ", " + favoritedExpression + " AS favorited FROM problem p WHERE " + where
                        + " ORDER BY p.updated_at DESC, p.id DESC LIMIT ? OFFSET ?",
                MAPPER, queryArguments.toArray());
        attachTags(rows);
        return new Models.Page<>(rows, total == null ? 0 : total);
    }

    public void attachTags(List<Models.ProblemRow> problems) {
        if (problems.isEmpty()) {
            return;
        }
        Map<Long, Models.ProblemRow> index = new LinkedHashMap<>();
        List<Object> ids = new ArrayList<>();
        StringBuilder placeholders = new StringBuilder();
        for (Models.ProblemRow row : problems) {
            index.put(row.id, row);
            ids.add(row.id);
            if (placeholders.length() > 0) {
                placeholders.append(',');
            }
            placeholders.append('?');
        }
        List<Object[]> relations = jdbc.query(
                "SELECT pt.problem_id, t.id, t.name, t.created_at FROM problem_tag pt "
                        + "JOIN tag t ON t.id = pt.tag_id WHERE pt.problem_id IN (" + placeholders + ") "
                        + "ORDER BY t.name ASC",
                (rs, index0) -> new Object[]{
                        Rows.lng(rs, "problem_id"),
                        Rows.lng(rs, "id"),
                        Rows.text(rs, "name"),
                        Rows.time(rs, "created_at")
                }, ids.toArray());
        for (Object[] relation : relations) {
            Models.ProblemRow row = index.get((Long) relation[0]);
            if (row == null) {
                continue;
            }
            Models.TagRow tag = new Models.TagRow();
            tag.id = (Long) relation[1];
            tag.name = (String) relation[2];
            tag.createdAt = (LocalDateTime) relation[3];
            row.tags.add(tag);
        }
    }

    public List<Models.TagRow> loadTags(long problemId) {
        return jdbc.query(
                "SELECT t.id, t.name, t.created_at FROM problem_tag pt JOIN tag t ON t.id = pt.tag_id "
                        + "WHERE pt.problem_id = ? ORDER BY t.name ASC",
                (rs, index) -> {
                    Models.TagRow tag = new Models.TagRow();
                    tag.id = Rows.lng(rs, "id");
                    tag.name = Rows.text(rs, "name");
                    tag.createdAt = Rows.time(rs, "created_at");
                    return tag;
                }, problemId);
    }

    public long create(Models.ProblemRow problem) {
        String sql = "INSERT INTO problem (title, difficulty, description, input_desc, output_desc, "
                + "sample_input, sample_output, hint, time_limit_ms, memory_limit_mb, status, version, created_by) "
                + "VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 1, ?)";
        org.springframework.jdbc.support.GeneratedKeyHolder keyHolder =
                new org.springframework.jdbc.support.GeneratedKeyHolder();
        jdbc.update(connection -> {
            java.sql.PreparedStatement statement =
                    connection.prepareStatement(sql, java.sql.Statement.RETURN_GENERATED_KEYS);
            statement.setString(1, problem.title);
            statement.setInt(2, problem.difficulty);
            statement.setString(3, problem.description);
            statement.setString(4, problem.inputDesc);
            statement.setString(5, problem.outputDesc);
            statement.setString(6, problem.sampleInput);
            statement.setString(7, problem.sampleOutput);
            statement.setString(8, problem.hint);
            statement.setLong(9, problem.timeLimitMs);
            statement.setLong(10, problem.memoryLimitMb);
            statement.setLong(11, problem.createdBy);
            return statement;
        }, keyHolder);
        Number key = keyHolder.getKey();
        return key == null ? 0 : key.longValue();
    }

    public void update(Models.ProblemRow problem) {
        int affected = jdbc.update(
                "UPDATE problem SET title = ?, difficulty = ?, description = ?, input_desc = ?, output_desc = ?, "
                        + "sample_input = ?, sample_output = ?, hint = ?, time_limit_ms = ?, memory_limit_mb = ?, "
                        + "version = version + 1 WHERE id = ? AND version = ? AND is_deleted = 0",
                problem.title, problem.difficulty, problem.description, problem.inputDesc, problem.outputDesc,
                problem.sampleInput, problem.sampleOutput, problem.hint, problem.timeLimitMs,
                problem.memoryLimitMb, problem.id, problem.version);
        if (affected == 0) {
            try {
                get(problem.id);
            } catch (RepositoryException error) {
                throw RepositoryException.notFound();
            }
            throw RepositoryException.stale();
        }
    }

    public void setStatus(long id, int status) {
        int affected = jdbc.update(
                "UPDATE problem SET status = ?, version = version + 1 WHERE id = ? AND is_deleted = 0", status, id);
        if (affected == 0) {
            throw RepositoryException.notFound();
        }
    }

    public void softDelete(long id) {
        int affected = jdbc.update(
                "UPDATE problem SET is_deleted = 1, version = version + 1 WHERE id = ? AND is_deleted = 0", id);
        if (affected == 0) {
            throw RepositoryException.notFound();
        }
    }

    public Models.Page<Models.ProblemRow> listFavorites(long userId, int page, int pageSize) {
        Long total = jdbc.queryForObject(
                "SELECT COUNT(*) FROM problem_favorite f JOIN problem p ON p.id = f.problem_id "
                        + "WHERE f.user_id = ? AND p.is_deleted = 0 AND p.status = 1", Long.class, userId);
        List<Models.ProblemRow> rows = jdbc.query(
                "SELECT " + COLUMNS + ", 1 AS favorited FROM problem_favorite f "
                        + "JOIN problem p ON p.id = f.problem_id "
                        + "WHERE f.user_id = ? AND p.is_deleted = 0 AND p.status = 1 "
                        + "ORDER BY f.created_at DESC, p.id DESC LIMIT ? OFFSET ?",
                MAPPER, userId, pageSize, (long) (page - 1) * pageSize);
        attachTags(rows);
        return new Models.Page<>(rows, total == null ? 0 : total);
    }

    public Models.TestCaseMetaResult replaceTestCases(long problemId, List<Models.TestCaseInput> cases,
                                                      long totalBytes) {
        Models.TestCaseMetaResult result = new Models.TestCaseMetaResult();
        transactions.executeWithoutResult(status -> {
            List<Long> versions = jdbc.queryForList(
                    "SELECT case_version FROM problem WHERE id = ? AND is_deleted = 0 FOR UPDATE",
                    Long.class, problemId);
            if (versions.isEmpty()) {
                throw RepositoryException.notFound();
            }
            long newVersion = versions.get(0) + 1;
            List<Object[]> batch = new ArrayList<>(cases.size());
            for (Models.TestCaseInput item : cases) {
                batch.add(new Object[]{problemId, newVersion, item.caseNo, item.input, item.output});
            }
            jdbc.batchUpdate(
                    "INSERT INTO oj_judge.test_case (problem_id, case_version, case_no, input_data, output_data) "
                            + "VALUES (?, ?, ?, ?, ?)", batch);
            LocalDateTime now = com.oj.httpx.Times.now();
            jdbc.update(
                    "UPDATE problem SET case_version = ?, case_count = ?, case_bytes = ?, case_updated_at = ? "
                            + "WHERE id = ?",
                    newVersion, cases.size(), totalBytes, now, problemId);
            result.caseVersion = newVersion;
            result.caseCount = cases.size();
            result.caseBytes = totalBytes;
            result.updatedAt = now;
        });
        return result;
    }
}
