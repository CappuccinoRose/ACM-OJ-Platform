package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

const problemColumns = `p.id, p.title, p.difficulty, p.description, p.input_desc, p.output_desc,
	p.sample_input, p.sample_output, p.hint, p.time_limit_ms, p.memory_limit_mb,
	p.case_version, p.case_count, p.case_bytes, p.case_updated_at, p.status,
	p.version, p.submit_count, p.accepted_count, p.is_deleted, p.created_by, p.created_at, p.updated_at`

func scanProblem(row interface{ Scan(...any) error }, withFavorited bool) (Problem, error) {
	var (
		problem                         Problem
		inputDesc, outputDesc           sql.NullString
		sampleInput, sampleOutput, hint sql.NullString
		caseUpdatedAt                   sql.NullTime
		favorited                       bool
	)
	destinations := []any{
		&problem.ID, &problem.Title, &problem.Difficulty, &problem.Description, &inputDesc, &outputDesc,
		&sampleInput, &sampleOutput, &hint, &problem.TimeLimitMs, &problem.MemoryLimitMb,
		&problem.CaseVersion, &problem.CaseCount, &problem.CaseBytes, &caseUpdatedAt, &problem.Status,
		&problem.Version, &problem.SubmitCount, &problem.AcceptedCount, &problem.IsDeleted,
		&problem.CreatedBy, &problem.CreatedAt, &problem.UpdatedAt,
	}
	if withFavorited {
		destinations = append(destinations, &favorited)
	}
	if err := row.Scan(destinations...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Problem{}, ErrNotFound
		}
		return Problem{}, err
	}
	problem.InputDesc = nullStringPtr(inputDesc)
	problem.OutputDesc = nullStringPtr(outputDesc)
	problem.SampleInput = nullStringPtr(sampleInput)
	problem.SampleOutput = nullStringPtr(sampleOutput)
	problem.Hint = nullStringPtr(hint)
	if caseUpdatedAt.Valid {
		value := caseUpdatedAt.Time
		problem.CaseUpdatedAt = &value
	}
	problem.Favorited = favorited
	return problem, nil
}

func nullStringPtr(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	copied := value.String
	return &copied
}

// GetProblem 读取未删除题目；不存在返回 ErrNotFound。
func (s *Store) GetProblem(ctx context.Context, id int64) (Problem, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT `+problemColumns+` FROM problem p WHERE p.id = ? AND p.is_deleted = 0`, id)
	return scanProblem(row, false)
}

// GetProblemWithFavorite 读取题目并标记当前用户是否收藏。
func (s *Store) GetProblemWithFavorite(ctx context.Context, id, userID int64) (Problem, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT `+problemColumns+`,
		        EXISTS(SELECT 1 FROM problem_favorite f WHERE f.problem_id = p.id AND f.user_id = ?) AS favorited
		   FROM problem p WHERE p.id = ? AND p.is_deleted = 0`, userID, id)
	return scanProblem(row, true)
}

// ListProblems 返回题目列表与总数；管理员与普通用户的 status 条件由上层决定。
func (s *Store) ListProblems(ctx context.Context, filter ProblemListFilter, admin bool) ([]Problem, int64, error) {
	conditions := []string{"p.is_deleted = 0"}
	args := make([]any, 0, 8)
	if filter.Keyword != "" {
		conditions = append(conditions, "p.title LIKE ?")
		args = append(args, "%"+filter.Keyword+"%")
	}
	if filter.Difficulty != nil {
		conditions = append(conditions, "p.difficulty = ?")
		args = append(args, *filter.Difficulty)
	}
	if filter.TagID != nil {
		conditions = append(conditions, "EXISTS(SELECT 1 FROM problem_tag pt WHERE pt.problem_id = p.id AND pt.tag_id = ?)")
		args = append(args, *filter.TagID)
	}
	if admin && filter.Status != nil {
		conditions = append(conditions, "p.status = ?")
		args = append(args, *filter.Status)
	} else if !admin {
		conditions = append(conditions, "p.status = 1")
	}
	where := strings.Join(conditions, " AND ")

	var total int64
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM problem p WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	favoritedExpr := "0"
	queryArgs := append([]any{}, args...)
	if filter.UserID > 0 {
		favoritedExpr = "EXISTS(SELECT 1 FROM problem_favorite f WHERE f.problem_id = p.id AND f.user_id = ?)"
		queryArgs = append([]any{filter.UserID}, queryArgs...)
	}
	query := `SELECT ` + problemColumns + `, ` + favoritedExpr + ` AS favorited
	            FROM problem p WHERE ` + where + `
	           ORDER BY p.updated_at DESC, p.id DESC LIMIT ? OFFSET ?`
	queryArgs = append(queryArgs, filter.PageSize, (filter.Page-1)*filter.PageSize)
	rows, err := s.DB.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	problems := make([]Problem, 0, filter.PageSize)
	for rows.Next() {
		problem, err := scanProblem(rows, true)
		if err != nil {
			return nil, 0, err
		}
		problems = append(problems, problem)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := s.attachTags(ctx, problems); err != nil {
		return nil, 0, err
	}
	return problems, total, nil
}

func (s *Store) attachTags(ctx context.Context, problems []Problem) error {
	if len(problems) == 0 {
		return nil
	}
	ids := make([]any, 0, len(problems))
	index := make(map[int64]int, len(problems))
	placeholders := make([]string, 0, len(problems))
	for i := range problems {
		ids = append(ids, problems[i].ID)
		index[problems[i].ID] = i
		placeholders = append(placeholders, "?")
	}
	query := `SELECT pt.problem_id, t.id, t.name, t.created_at
	            FROM problem_tag pt JOIN tag t ON t.id = pt.tag_id
	           WHERE pt.problem_id IN (` + strings.Join(placeholders, ",") + `)
	           ORDER BY t.name ASC`
	rows, err := s.DB.QueryContext(ctx, query, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var problemID int64
		var tag Tag
		if err := rows.Scan(&problemID, &tag.ID, &tag.Name, &tag.CreatedAt); err != nil {
			return err
		}
		if position, ok := index[problemID]; ok {
			problems[position].Tags = append(problems[position].Tags, tag)
		}
	}
	return rows.Err()
}

// LoadProblemTags 读取单题标签。
func (s *Store) LoadProblemTags(ctx context.Context, problemID int64) ([]Tag, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT t.id, t.name, t.created_at FROM problem_tag pt JOIN tag t ON t.id = pt.tag_id
		  WHERE pt.problem_id = ? ORDER BY t.name ASC`, problemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tags := make([]Tag, 0, 4)
	for rows.Next() {
		var tag Tag
		if err := rows.Scan(&tag.ID, &tag.Name, &tag.CreatedAt); err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}

// CreateProblem 创建草稿。
func (s *Store) CreateProblem(ctx context.Context, problem Problem) (int64, error) {
	result, err := s.DB.ExecContext(ctx,
		`INSERT INTO problem (title, difficulty, description, input_desc, output_desc,
		        sample_input, sample_output, hint, time_limit_ms, memory_limit_mb,
		        status, version, created_by)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 1, ?)`,
		problem.Title, problem.Difficulty, problem.Description, problem.InputDesc, problem.OutputDesc,
		problem.SampleInput, problem.SampleOutput, problem.Hint, problem.TimeLimitMs, problem.MemoryLimitMb,
		problem.CreatedBy,
	)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// UpdateProblem 以 version 做乐观锁；冲突返回 ErrStale。
func (s *Store) UpdateProblem(ctx context.Context, problem Problem) error {
	result, err := s.DB.ExecContext(ctx,
		`UPDATE problem SET title = ?, difficulty = ?, description = ?, input_desc = ?, output_desc = ?,
		        sample_input = ?, sample_output = ?, hint = ?, time_limit_ms = ?, memory_limit_mb = ?,
		        version = version + 1
		  WHERE id = ? AND version = ? AND is_deleted = 0`,
		problem.Title, problem.Difficulty, problem.Description, problem.InputDesc, problem.OutputDesc,
		problem.SampleInput, problem.SampleOutput, problem.Hint, problem.TimeLimitMs, problem.MemoryLimitMb,
		problem.ID, problem.Version,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		if _, err := s.GetProblem(ctx, problem.ID); errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return ErrStale
	}
	return nil
}

// SetProblemStatus 更新题目状态并递增乐观锁版本。
func (s *Store) SetProblemStatus(ctx context.Context, id int64, status uint8) error {
	result, err := s.DB.ExecContext(ctx,
		`UPDATE problem SET status = ?, version = version + 1 WHERE id = ? AND is_deleted = 0`, status, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// SoftDeleteProblem 逻辑删除。
func (s *Store) SoftDeleteProblem(ctx context.Context, id int64) error {
	result, err := s.DB.ExecContext(ctx,
		`UPDATE problem SET is_deleted = 1, version = version + 1 WHERE id = ? AND is_deleted = 0`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}
