package com.oj.repository;

import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Repository;

/** 平台概览统计；提交计数包含归档表。 */
@Repository
public class StatisticStore {

    private final JdbcTemplate jdbc;

    public StatisticStore(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public Models.OverviewStats overview() {
        Models.OverviewStats stats = new Models.OverviewStats();
        Long users = jdbc.queryForObject("SELECT COUNT(*) FROM user", Long.class);
        stats.userCount = users == null ? 0 : users;
        Long problems = jdbc.queryForObject(
                "SELECT COUNT(*) FROM problem WHERE is_deleted = 0 AND status = 1", Long.class);
        stats.problemCount = problems == null ? 0 : problems;
        Long submissions = jdbc.queryForObject("SELECT COUNT(*) FROM submit_record", Long.class);
        Long archived = jdbc.queryForObject("SELECT COUNT(*) FROM submit_record_archive", Long.class);
        stats.submissionCount = (submissions == null ? 0 : submissions) + (archived == null ? 0 : archived);
        Long accepted = jdbc.queryForObject(
                "SELECT COUNT(*) FROM submit_record WHERE status = 2", Long.class);
        Long archivedAccepted = jdbc.queryForObject(
                "SELECT COUNT(*) FROM submit_record_archive WHERE status = 2", Long.class);
        stats.acceptedSubmissionCount = (accepted == null ? 0 : accepted)
                + (archivedAccepted == null ? 0 : archivedAccepted);
        jdbc.query("SELECT difficulty, COUNT(*) AS total FROM problem "
                        + "WHERE is_deleted = 0 AND status = 1 GROUP BY difficulty",
                rs -> {
                    int difficulty = rs.getInt("difficulty");
                    long count = rs.getLong("total");
                    switch (difficulty) {
                        case 1 -> stats.easyCount = count;
                        case 2 -> stats.mediumCount = count;
                        case 3 -> stats.hardCount = count;
                        default -> {
                        }
                    }
                });
        return stats;
    }
}
