package repository

import "context"

// OverviewStats 汇总平台概览数据。
type OverviewStats struct {
	UserCount               int64
	ProblemCount            int64
	SubmissionCount         int64
	AcceptedSubmissionCount int64
	EasyCount               int64
	MediumCount             int64
	HardCount               int64
}

// Overview 查询平台概览；提交数包含归档表。
func (s *Store) Overview(ctx context.Context) (OverviewStats, error) {
	var stats OverviewStats
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM user`).Scan(&stats.UserCount); err != nil {
		return stats, err
	}
	if err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM problem WHERE is_deleted = 0 AND status = 1`).Scan(&stats.ProblemCount); err != nil {
		return stats, err
	}
	if err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM submit_record`).Scan(&stats.SubmissionCount); err != nil {
		return stats, err
	}
	var archivedCount int64
	if err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM submit_record_archive`).Scan(&archivedCount); err != nil {
		return stats, err
	}
	stats.SubmissionCount += archivedCount
	if err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM submit_record WHERE status = 2`).Scan(&stats.AcceptedSubmissionCount); err != nil {
		return stats, err
	}
	var archivedAccepted int64
	if err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM submit_record_archive WHERE status = 2`).Scan(&archivedAccepted); err != nil {
		return stats, err
	}
	stats.AcceptedSubmissionCount += archivedAccepted
	rows, err := s.DB.QueryContext(ctx,
		`SELECT difficulty, COUNT(*) FROM problem
		  WHERE is_deleted = 0 AND status = 1 GROUP BY difficulty`)
	if err != nil {
		return stats, err
	}
	defer rows.Close()
	for rows.Next() {
		var difficulty uint8
		var count int64
		if err := rows.Scan(&difficulty, &count); err != nil {
			return stats, err
		}
		switch difficulty {
		case 1:
			stats.EasyCount = count
		case 2:
			stats.MediumCount = count
		case 3:
			stats.HardCount = count
		}
	}
	return stats, rows.Err()
}
