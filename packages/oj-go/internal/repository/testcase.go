package repository

import (
	"context"
	"database/sql"
	"time"
)

// ReplaceTestCases 在同一事务内递增版本、更新元信息并插入新版本用例。
// 旧版本保留，由清理任务按引用删除；任何失败都回滚，版本不变。
func (s *Store) ReplaceTestCases(ctx context.Context, problemID int64, cases []TestCaseInput, totalBytes int64) (Problem, error) {
	var updated Problem
	err := s.WithTx(ctx, func(tx *sql.Tx) error {
		var currentVersion int64
		err := tx.QueryRowContext(ctx,
			`SELECT case_version FROM problem WHERE id = ? AND is_deleted = 0 FOR UPDATE`, problemID).
			Scan(&currentVersion)
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		newVersion := currentVersion + 1

		statement, err := tx.PrepareContext(ctx,
			`INSERT INTO oj_judge.test_case (problem_id, case_version, case_no, input_data, output_data)
			 VALUES (?, ?, ?, ?, ?)`)
		if err != nil {
			return err
		}
		defer statement.Close()
		for _, item := range cases {
			if _, err := statement.ExecContext(ctx, problemID, newVersion, item.CaseNo, item.Input, item.Output); err != nil {
				return err
			}
		}

		now := time.Now()
		if _, err := tx.ExecContext(ctx,
			`UPDATE problem SET case_version = ?, case_count = ?, case_bytes = ?,
			        case_updated_at = ?
			  WHERE id = ?`,
			newVersion, len(cases), totalBytes, now, problemID,
		); err != nil {
			return err
		}
		updated = Problem{
			ID:            problemID,
			CaseVersion:   newVersion,
			CaseCount:     int64(len(cases)),
			CaseBytes:     totalBytes,
			CaseUpdatedAt: &now,
		}
		return nil
	})
	return updated, err
}
