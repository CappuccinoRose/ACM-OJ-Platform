package com.oj.repository;

import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Repository;
import org.springframework.transaction.support.TransactionTemplate;

/** oj.submit_record 与 oj.submit_record_archive 数据访问（冷热路由）。 */
@Repository
public class SubmissionStore {

    private static final String DETAIL_COLUMNS = "id, public_id, user_id, problem_id, problem_title, language, code, "
            + "code_length, status, time_limit_ms, memory_limit_mb, case_version, case_count, "
            + "judge_time_ms, judge_memory_kb, error_message, detail_json, idempotency_key, "
            + "judge_started_at, judge_finished_at, created_at";

    private static final String SUMMARY_COLUMNS = "id, public_id, user_id, problem_id, problem_title, language, "
            + "status, judge_time_ms, judge_memory_kb, created_at";

    private static final RowMapper<Models.SubmissionRow> DETAIL_MAPPER = (rs, index) -> {
        Models.SubmissionRow row = baseRow(rs);
        row.code = Rows.text(rs, "code");
        row.codeLength = Rows.lng(rs, "code_length");
        row.timeLimitMs = Rows.lng(rs, "time_limit_ms");
        row.memoryLimitMb = Rows.lng(rs, "memory_limit_mb");
        row.caseVersion = Rows.lng(rs, "case_version");
        row.caseCount = Rows.lng(rs, "case_count");
        row.errorMessage = Rows.text(rs, "error_message");
        row.detailJson = Rows.text(rs, "detail_json");
        row.idempotencyKey = Rows.text(rs, "idempotency_key");
        row.judgeStartedAt = Rows.time(rs, "judge_started_at");
        row.judgeFinishedAt = Rows.time(rs, "judge_finished_at");
        return row;
    };

    private static final RowMapper<Models.SubmissionRow> SUMMARY_MAPPER = (rs, index) -> baseRow(rs);

    private static Models.SubmissionRow baseRow(java.sql.ResultSet rs) throws java.sql.SQLException {
        Models.SubmissionRow row = new Models.SubmissionRow();
        row.id = Rows.lng(rs, "id");
        row.publicId = Rows.text(rs, "public_id");
        row.userId = Rows.lng(rs, "user_id");
        row.problemId = Rows.lng(rs, "problem_id");
        row.problemTitle = Rows.text(rs, "problem_title");
        row.language = Rows.text(rs, "language");
        row.status = Rows.integer(rs, "status");
        row.judgeTimeMs = Rows.boxedLong(rs, "judge_time_ms");
        row.judgeMemoryKb = Rows.boxedLong(rs, "judge_memory_kb");
        row.createdAt = Rows.time(rs, "created_at");
        return row;
    }

    private final JdbcTemplate jdbc;
    private final TransactionTemplate transactions;

    public SubmissionStore(JdbcTemplate jdbc, TransactionTemplate transactions) {
        this.jdbc = jdbc;
        this.transactions = transactions;
    }

    public void create(Models.SubmissionRow row) {
        try {
            jdbc.update("INSERT INTO submit_record (id, public_id, user_id, problem_id, problem_title, language, "
                            + "code, code_length, status, time_limit_ms, memory_limit_mb, case_version, case_count, "
                            + "idempotency_key, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?, ?, ?)",
                    row.id, row.publicId, row.userId, row.problemId, row.problemTitle, row.language,
                    row.code, row.codeLength, row.timeLimitMs, row.memoryLimitMb, row.caseVersion,
                    row.caseCount, row.idempotencyKey, row.createdAt);
        } catch (DuplicateKeyException error) {
            throw RepositoryException.duplicate();
        }
    }

    public Models.SubmissionRow findByIdempotencyKey(String key) {
        List<Models.SubmissionRow> rows = jdbc.query(
                "SELECT " + DETAIL_COLUMNS + " FROM submit_record WHERE idempotency_key = ? "
                        + "ORDER BY created_at DESC, id DESC LIMIT 1", DETAIL_MAPPER, key);
        if (!rows.isEmpty()) {
            return rows.get(0);
        }
        List<Models.SubmissionRow> archived = jdbc.query(
                "SELECT " + DETAIL_COLUMNS + " FROM submit_record_archive WHERE idempotency_key = ? "
                        + "ORDER BY created_at DESC, id DESC LIMIT 1", DETAIL_MAPPER, key);
        if (!archived.isEmpty()) {
            return archived.get(0);
        }
        throw RepositoryException.notFound();
    }

    public Models.SubmissionRow getByPublicId(String publicId) {
        List<Models.SubmissionRow> rows = jdbc.query(
                "SELECT " + DETAIL_COLUMNS + " FROM submit_record WHERE public_id = ? LIMIT 1",
                DETAIL_MAPPER, publicId);
        if (!rows.isEmpty()) {
            return rows.get(0);
        }
        List<Models.SubmissionRow> archived = jdbc.query(
                "SELECT " + DETAIL_COLUMNS + " FROM submit_record_archive WHERE public_id = ? LIMIT 1",
                DETAIL_MAPPER, publicId);
        if (!archived.isEmpty()) {
            return archived.get(0);
        }
        throw RepositoryException.notFound();
    }

    public boolean ownsSubmission(long userId, String publicId) {
        Long count = jdbc.queryForObject(
                "SELECT COUNT(*) FROM submit_record WHERE public_id = ? AND user_id = ?",
                Long.class, publicId, userId);
        if (count != null && count > 0) {
            return true;
        }
        Long archived = jdbc.queryForObject(
                "SELECT COUNT(*) FROM submit_record_archive WHERE public_id = ? AND user_id = ?",
                Long.class, publicId, userId);
        return archived != null && archived > 0;
    }

    public Models.SubmissionPage list(Models.SubmissionListFilter filter) {
        int limit = filter.pageSize + 1;
        List<Models.SubmissionRow> hot = queryTable("submit_record", filter, limit);
        if (hot.size() >= limit) {
            return new Models.SubmissionPage(hot.subList(0, filter.pageSize),
                    cursorOf(hot.get(filter.pageSize - 1)));
        }

        Models.SubmissionListFilter archiveFilter = copy(filter);
        if (!hot.isEmpty()) {
            archiveFilter.cursor = cursorOf(hot.get(hot.size() - 1));
        }
        int remaining = limit - hot.size();
        List<Models.SubmissionRow> archived = queryTable("submit_record_archive", archiveFilter, remaining);
        List<Models.SubmissionRow> items = new ArrayList<>(hot.size() + archived.size());
        items.addAll(hot);
        items.addAll(archived);
        if (items.size() >= limit) {
            return new Models.SubmissionPage(items.subList(0, filter.pageSize),
                    cursorOf(items.get(filter.pageSize - 1)));
        }
        return new Models.SubmissionPage(items, null);
    }

    private Models.SubmissionListFilter copy(Models.SubmissionListFilter filter) {
        Models.SubmissionListFilter copy = new Models.SubmissionListFilter();
        copy.userId = filter.userId;
        copy.problemId = filter.problemId;
        copy.status = filter.status;
        copy.language = filter.language;
        copy.from = filter.from;
        copy.to = filter.to;
        copy.cursor = filter.cursor;
        copy.pageSize = filter.pageSize;
        return copy;
    }

    private Models.SubmissionCursor cursorOf(Models.SubmissionRow row) {
        if (row == null || row.id == 0) {
            return null;
        }
        Models.SubmissionCursor cursor = new Models.SubmissionCursor();
        cursor.createdAt = row.createdAt;
        cursor.id = row.id;
        return cursor;
    }

    private List<Models.SubmissionRow> queryTable(String table, Models.SubmissionListFilter filter, int limit) {
        List<String> conditions = new ArrayList<>();
        List<Object> arguments = new ArrayList<>();
        conditions.add("1 = 1");
        if (filter.userId != null) {
            conditions.add("user_id = ?");
            arguments.add(filter.userId);
        }
        if (filter.problemId != null) {
            conditions.add("problem_id = ?");
            arguments.add(filter.problemId);
        }
        if (filter.status != null) {
            conditions.add("status = ?");
            arguments.add(filter.status);
        }
        if (filter.language != null && !filter.language.isEmpty()) {
            conditions.add("language = ?");
            arguments.add(filter.language);
        }
        if (filter.from != null) {
            conditions.add("created_at >= ?");
            arguments.add(filter.from);
        }
        if (filter.to != null) {
            conditions.add("created_at <= ?");
            arguments.add(filter.to);
        }
        if (filter.cursor != null) {
            conditions.add("(created_at < ? OR (created_at = ? AND id < ?))");
            arguments.add(filter.cursor.createdAt);
            arguments.add(filter.cursor.createdAt);
            arguments.add(filter.cursor.id);
        }
        arguments.add(limit);
        return jdbc.query("SELECT " + SUMMARY_COLUMNS + " FROM " + table + " WHERE "
                        + String.join(" AND ", conditions) + " ORDER BY created_at DESC, id DESC LIMIT ?",
                SUMMARY_MAPPER, arguments.toArray());
    }

    public boolean markJudging(String publicId, LocalDateTime startedAt) {
        return jdbc.update(
                "UPDATE submit_record SET status = 1, judge_started_at = COALESCE(judge_started_at, ?) "
                        + "WHERE public_id = ? AND status = 0", startedAt, publicId) > 0;
    }

    public boolean applyResult(String publicId, int status, long judgeTimeMs, long judgeMemoryKb,
                               String errorMessage, String detailJson, LocalDateTime finishedAt) {
        Boolean applied = transactions.execute(transaction -> {
            List<Object[]> rows = jdbc.query(
                    "SELECT id, user_id, problem_id, status FROM submit_record WHERE public_id = ? FOR UPDATE",
                    (rs, index) -> new Object[]{
                            Rows.lng(rs, "id"), Rows.lng(rs, "user_id"),
                            Rows.lng(rs, "problem_id"), Rows.integer(rs, "status")
                    }, publicId);
            if (rows.isEmpty()) {
                return false;
            }
            long id = (Long) rows.get(0)[0];
            long userId = (Long) rows.get(0)[1];
            long problemId = (Long) rows.get(0)[2];
            int current = (Integer) rows.get(0)[3];
            if (current >= 2) {
                return false;
            }

            long priorAccepted = 0;
            if (status == 2) {
                Long count = jdbc.queryForObject(
                        "SELECT (SELECT COUNT(*) FROM submit_record WHERE user_id = ? AND problem_id = ? "
                                + "AND status = 2 AND id <> ?) + (SELECT COUNT(*) FROM submit_record_archive "
                                + "WHERE user_id = ? AND problem_id = ? AND status = 2)",
                        Long.class, userId, problemId, id, userId, problemId);
                priorAccepted = count == null ? 0 : count;
            }

            int affected = jdbc.update(
                    "UPDATE submit_record SET status = ?, judge_time_ms = ?, judge_memory_kb = ?, "
                            + "error_message = ?, detail_json = ?, "
                            + "judge_started_at = COALESCE(judge_started_at, ?), judge_finished_at = ? "
                            + "WHERE id = ? AND status IN (0, 1)",
                    status, judgeTimeMs, judgeMemoryKb, errorMessage, detailJson,
                    finishedAt, finishedAt, id);
            if (affected == 0) {
                return false;
            }

            long solvedIncrement = status == 2 && priorAccepted == 0 ? 1 : 0;
            jdbc.update("UPDATE user SET submit_count = submit_count + 1, solved_count = solved_count + ? "
                    + "WHERE id = ?", solvedIncrement, userId);
            long acceptedIncrement = status == 2 ? 1 : 0;
            jdbc.update("UPDATE problem SET submit_count = submit_count + 1, accepted_count = accepted_count + ? "
                    + "WHERE id = ?", acceptedIncrement, problemId);
            return true;
        });
        return Boolean.TRUE.equals(applied);
    }

    public List<Long> listJudgingIds() {
        return jdbc.queryForList("SELECT id FROM submit_record WHERE status = 1", Long.class);
    }
}
