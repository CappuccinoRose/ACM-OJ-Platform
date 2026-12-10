package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

const submissionDetailColumns = `id, public_id, user_id, problem_id, problem_title, language, code, code_length,
	status, time_limit_ms, memory_limit_mb, case_version, case_count,
	judge_time_ms, judge_memory_kb, error_message, detail_json, idempotency_key,
	judge_started_at, judge_finished_at, created_at`

const submissionSummaryColumns = `id, public_id, user_id, problem_id, problem_title, language,
	status, judge_time_ms, judge_memory_kb, created_at`

func scanSubmissionDetail(row interface{ Scan(...any) error }) (Submission, error) {
	var submission Submission
	err := row.Scan(
		&submission.ID, &submission.PublicID, &submission.UserID, &submission.ProblemID,
		&submission.ProblemTitle, &submission.Language, &submission.Code, &submission.CodeLength,
		&submission.Status, &submission.TimeLimitMs, &submission.MemoryLimitMb,
		&submission.CaseVersion, &submission.CaseCount,
		&submission.JudgeTimeMs, &submission.JudgeMemoryKB, &submission.ErrorMessage,
		&submission.DetailJSON, &submission.IdempotencyKey,
		&submission.JudgeStartedAt, &submission.JudgeFinishedAt, &submission.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Submission{}, ErrNotFound
	}
	return submission, err
}

func scanSubmissionSummary(row interface{ Scan(...any) error }) (Submission, error) {
	var submission Submission
	err := row.Scan(
		&submission.ID, &submission.PublicID, &submission.UserID, &submission.ProblemID,
		&submission.ProblemTitle, &submission.Language,
		&submission.Status, &submission.JudgeTimeMs, &submission.JudgeMemoryKB, &submission.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Submission{}, ErrNotFound
	}
	return submission, err
}

// CreateSubmission 插入 PENDING 记录与快照；幂等唯一键冲突返回 ErrDuplicate。
func (s *Store) CreateSubmission(ctx context.Context, submission Submission) error {
	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO submit_record (id, public_id, user_id, problem_id, problem_title, language,
		        code, code_length, status, time_limit_ms, memory_limit_mb, case_version, case_count,
		        idempotency_key, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?, ?, ?)`,
		submission.ID, submission.PublicID, submission.UserID, submission.ProblemID, submission.ProblemTitle,
		submission.Language, submission.Code, submission.CodeLength, submission.TimeLimitMs,
		submission.MemoryLimitMb, submission.CaseVersion, submission.CaseCount,
		submission.IdempotencyKey, submission.CreatedAt,
	)
	if err != nil {
		if isDuplicateKey(err) {
			return ErrDuplicate
		}
		return err
	}
	return nil
}

// FindByIdempotencyKey 在热表与归档表查找首次记录。
func (s *Store) FindByIdempotencyKey(ctx context.Context, key string) (Submission, error) {
	submission, err := scanSubmissionDetail(s.DB.QueryRowContext(ctx,
		`SELECT `+submissionDetailColumns+` FROM submit_record
		  WHERE idempotency_key = ? ORDER BY created_at DESC, id DESC LIMIT 1`, key))
	if err == nil {
		return submission, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return Submission{}, err
	}
	return scanSubmissionDetail(s.DB.QueryRowContext(ctx,
		`SELECT `+submissionDetailColumns+` FROM submit_record_archive
		  WHERE idempotency_key = ? ORDER BY created_at DESC, id DESC LIMIT 1`, key))
}

// GetSubmissionByPublicID 先查热表，未命中再查归档表。
func (s *Store) GetSubmissionByPublicID(ctx context.Context, publicID string) (Submission, error) {
	submission, err := scanSubmissionDetail(s.DB.QueryRowContext(ctx,
		`SELECT `+submissionDetailColumns+` FROM submit_record WHERE public_id = ? LIMIT 1`, publicID))
	if err == nil {
		return submission, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return Submission{}, err
	}
	return scanSubmissionDetail(s.DB.QueryRowContext(ctx,
		`SELECT `+submissionDetailColumns+` FROM submit_record_archive WHERE public_id = ? LIMIT 1`, publicID))
}

// OwnsSubmission 校验提交归属，用于 WebSocket 订阅。
func (s *Store) OwnsSubmission(ctx context.Context, userID int64, publicID string) (bool, error) {
	var count int
	err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM submit_record WHERE public_id = ? AND user_id = ?`, publicID, userID).Scan(&count)
	if err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}
	err = s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM submit_record_archive WHERE public_id = ? AND user_id = ?`, publicID, userID).Scan(&count)
	return count > 0, err
}

// ListSubmissions 先查热表，不足一页再查归档表；两段按 (created_at, id) 降序拼接。
func (s *Store) ListSubmissions(ctx context.Context, filter SubmissionListFilter) ([]Submission, *SubmissionCursor, error) {
	limit := filter.PageSize + 1
	items, err := s.querySubmissionTable(ctx, "submit_record", filter, limit)
	if err != nil {
		return nil, nil, err
	}
	if len(items) >= limit {
		return items[:filter.PageSize], cursorOf(items[filter.PageSize-1]), nil
	}

	archiveFilter := filter
	if len(items) > 0 {
		archiveFilter.Cursor = cursorOf(items[len(items)-1])
	}
	remaining := limit - len(items)
	archived, err := s.querySubmissionTable(ctx, "submit_record_archive", archiveFilter, remaining)
	if err != nil {
		return nil, nil, err
	}
	items = append(items, archived...)
	if len(items) >= limit {
		return items[:filter.PageSize], cursorOf(items[filter.PageSize-1]), nil
	}
	return items, nil, nil
}

func cursorOf(submission Submission) *SubmissionCursor {
	if submission.ID == 0 {
		return nil
	}
	return &SubmissionCursor{CreatedAt: submission.CreatedAt, ID: submission.ID}
}

func (s *Store) querySubmissionTable(ctx context.Context, table string, filter SubmissionListFilter, limit int) ([]Submission, error) {
	conditions := []string{"1 = 1"}
	args := make([]any, 0, 10)
	if filter.UserID != nil {
		conditions = append(conditions, "user_id = ?")
		args = append(args, *filter.UserID)
	}
	if filter.ProblemID != nil {
		conditions = append(conditions, "problem_id = ?")
		args = append(args, *filter.ProblemID)
	}
	if filter.Status != nil {
		conditions = append(conditions, "status = ?")
		args = append(args, *filter.Status)
	}
	if filter.Language != "" {
		conditions = append(conditions, "language = ?")
		args = append(args, filter.Language)
	}
	if filter.From != nil {
		conditions = append(conditions, "created_at >= ?")
		args = append(args, *filter.From)
	}
	if filter.To != nil {
		conditions = append(conditions, "created_at <= ?")
		args = append(args, *filter.To)
	}
	if filter.Cursor != nil {
		conditions = append(conditions, "(created_at < ? OR (created_at = ? AND id < ?))")
		args = append(args, filter.Cursor.CreatedAt, filter.Cursor.CreatedAt, filter.Cursor.ID)
	}
	query := `SELECT ` + submissionSummaryColumns + ` FROM ` + table + ` WHERE ` +
		strings.Join(conditions, " AND ") + ` ORDER BY created_at DESC, id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Submission, 0, limit)
	for rows.Next() {
		submission, err := scanSubmissionSummary(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, submission)
	}
	return items, rows.Err()
}

// MarkJudging 把 PENDING 条件更新为 JUDGING，并记录开始时间。
func (s *Store) MarkJudging(ctx context.Context, publicID string, startedAt time.Time) (bool, error) {
	result, err := s.DB.ExecContext(ctx,
		`UPDATE submit_record SET status = 1, judge_started_at = COALESCE(judge_started_at, ?)
		  WHERE public_id = ? AND status = 0`, startedAt, publicID)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}

// ApplyResult 条件更新终态并同事务累加用户/题目统计；已达终态返回 false 且不覆盖。
func (s *Store) ApplyResult(
	ctx context.Context,
	publicID string,
	status uint8,
	judgeTimeMs, judgeMemoryKB int64,
	errorMessage, detailJSON *string,
	finishedAt time.Time,
) (bool, error) {
	applied := false
	err := s.WithTx(ctx, func(tx *sql.Tx) error {
		var (
			id, userID, problemID int64
			current               uint8
		)
		err := tx.QueryRowContext(ctx,
			`SELECT id, user_id, problem_id, status FROM submit_record WHERE public_id = ? FOR UPDATE`, publicID).
			Scan(&id, &userID, &problemID, &current)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if current >= 2 {
			return nil
		}

		var priorAccepted int64
		if status == 2 {
			if err := tx.QueryRowContext(ctx,
				`SELECT
				   (SELECT COUNT(*) FROM submit_record
				     WHERE user_id = ? AND problem_id = ? AND status = 2 AND id <> ?)
				 + (SELECT COUNT(*) FROM submit_record_archive
				     WHERE user_id = ? AND problem_id = ? AND status = 2)`,
				userID, problemID, id, userID, problemID).Scan(&priorAccepted); err != nil {
				return err
			}
		}

		result, err := tx.ExecContext(ctx,
			`UPDATE submit_record SET status = ?, judge_time_ms = ?, judge_memory_kb = ?,
			        error_message = ?, detail_json = ?,
			        judge_started_at = COALESCE(judge_started_at, ?), judge_finished_at = ?
			  WHERE id = ? AND status IN (0, 1)`,
			status, judgeTimeMs, judgeMemoryKB, errorMessage, detailJSON,
			finishedAt, finishedAt, id,
		)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return nil
		}
		applied = true

		solvedIncrement := int64(0)
		if status == 2 && priorAccepted == 0 {
			solvedIncrement = 1
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE user SET submit_count = submit_count + 1, solved_count = solved_count + ? WHERE id = ?`,
			solvedIncrement, userID); err != nil {
			return err
		}
		acceptedIncrement := int64(0)
		if status == 2 {
			acceptedIncrement = 1
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE problem SET submit_count = submit_count + 1, accepted_count = accepted_count + ? WHERE id = ?`,
			acceptedIncrement, problemID); err != nil {
			return err
		}
		return nil
	})
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return applied, err
}

// ListJudgingIDs 返回热表中处于 JUDGING 的提交内部编号，供健康检查判断心跳缺失。
func (s *Store) ListJudgingIDs(ctx context.Context) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM submit_record WHERE status = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]int64, 0, 16)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
