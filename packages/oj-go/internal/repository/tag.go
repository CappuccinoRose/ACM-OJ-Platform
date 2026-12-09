package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/go-sql-driver/mysql"
)

// ListTags 返回全部标签，按名称升序。
func (s *Store) ListTags(ctx context.Context) ([]Tag, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, created_at FROM tag ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tags := make([]Tag, 0, 16)
	for rows.Next() {
		var tag Tag
		if err := rows.Scan(&tag.ID, &tag.Name, &tag.CreatedAt); err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}

// CreateTag 创建标签；重名返回 ErrDuplicate。
func (s *Store) CreateTag(ctx context.Context, name string) (int64, error) {
	result, err := s.DB.ExecContext(ctx, `INSERT INTO tag (name) VALUES (?)`, name)
	if err != nil {
		if isDuplicateKey(err) {
			return 0, ErrDuplicate
		}
		return 0, err
	}
	return result.LastInsertId()
}

// GetTag 读取标签。
func (s *Store) GetTag(ctx context.Context, id int64) (Tag, error) {
	var tag Tag
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, created_at FROM tag WHERE id = ?`, id).
		Scan(&tag.ID, &tag.Name, &tag.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Tag{}, ErrNotFound
	}
	return tag, err
}

// RenameTag 重命名；重名返回 ErrDuplicate，不存在返回 ErrNotFound。
func (s *Store) RenameTag(ctx context.Context, id int64, name string) error {
	result, err := s.DB.ExecContext(ctx, `UPDATE tag SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		if isDuplicateKey(err) {
			return ErrDuplicate
		}
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		if _, err := s.GetTag(ctx, id); errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
	}
	return nil
}

// DeleteTag 删除标签并解除全部题目标签关联。
func (s *Store) DeleteTag(ctx context.Context, id int64) error {
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM problem_tag WHERE tag_id = ?`, id); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `DELETE FROM tag WHERE id = ?`, id)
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
	})
}

// AddFavorite 收藏题目；重复收藏视为成功。
func (s *Store) AddFavorite(ctx context.Context, userID, problemID int64) error {
	_, err := s.DB.ExecContext(ctx, `INSERT IGNORE INTO problem_favorite (user_id, problem_id) VALUES (?, ?)`, userID, problemID)
	return err
}

// RemoveFavorite 取消收藏；重复取消视为成功。
func (s *Store) RemoveFavorite(ctx context.Context, userID, problemID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM problem_favorite WHERE user_id = ? AND problem_id = ?`, userID, problemID)
	return err
}

// ListFavorites 返回收藏题目列表与总数。
func (s *Store) ListFavorites(ctx context.Context, userID int64, page, pageSize int) ([]Problem, int64, error) {
	var total int64
	if err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM problem_favorite f JOIN problem p ON p.id = f.problem_id
		  WHERE f.user_id = ? AND p.is_deleted = 0 AND p.status = 1`, userID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.DB.QueryContext(ctx,
		`SELECT `+problemColumns+`, 1 AS favorited
		   FROM problem_favorite f JOIN problem p ON p.id = f.problem_id
		  WHERE f.user_id = ? AND p.is_deleted = 0 AND p.status = 1
		  ORDER BY f.created_at DESC, p.id DESC LIMIT ? OFFSET ?`,
		userID, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	problems := make([]Problem, 0, pageSize)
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

func isDuplicateKey(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
