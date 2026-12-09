package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/go-sql-driver/mysql"
)

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var (
		user      User
		lastLogin sql.NullTime
	)
	err := row.Scan(
		&user.ID, &user.Username, &user.PasswordHash, &user.Role, &user.Status,
		&user.TokenVersion, &user.SubmitCount, &user.SolvedCount,
		&lastLogin, &user.CreatedAt, &user.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	if lastLogin.Valid {
		value := lastLogin.Time
		user.LastLoginAt = &value
	}
	return user, nil
}

// CreateUser 插入用户；用户名唯一冲突返回 ErrDuplicate。
func (s *Store) CreateUser(ctx context.Context, username, passwordHash string) (int64, error) {
	result, err := s.DB.ExecContext(ctx,
		`INSERT INTO user (username, password_hash, role, status, token_version) VALUES (?, ?, 0, 1, 1)`,
		username, passwordHash,
	)
	if err != nil {
		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			return 0, ErrDuplicate
		}
		return 0, err
	}
	return result.LastInsertId()
}

// GetUserByUsername 按用户名读取。
func (s *Store) GetUserByUsername(ctx context.Context, username string) (User, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT id, username, password_hash, role, status, token_version,
		        submit_count, solved_count, last_login_at, created_at, updated_at
		   FROM user WHERE username = ? LIMIT 1`, username)
	return scanUser(row)
}

// GetUserByID 按主键读取。
func (s *Store) GetUserByID(ctx context.Context, id int64) (User, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT id, username, password_hash, role, status, token_version,
		        submit_count, solved_count, last_login_at, created_at, updated_at
		   FROM user WHERE id = ? LIMIT 1`, id)
	return scanUser(row)
}

// TouchLogin 更新最近登录时间。
func (s *Store) TouchLogin(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE user SET last_login_at = CURRENT_TIMESTAMP(3) WHERE id = ?`, id)
	return err
}

// ChangePassword 同事务更新摘要并递增 token_version，使全部旧令牌失效。
func (s *Store) ChangePassword(ctx context.Context, id int64, passwordHash string) error {
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx,
			`UPDATE user SET password_hash = ?, token_version = token_version + 1 WHERE id = ?`,
			passwordHash, id,
		)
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

// UpdateUserStatus 更新状态并递增 token_version；凭证或状态变更即全部令牌失效。
func (s *Store) UpdateUserStatus(ctx context.Context, id int64, status uint8) error {
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx,
			`UPDATE user SET status = ?, token_version = token_version + 1 WHERE id = ?`,
			status, id,
		)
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

// ListUsers 返回后台用户列表与总数。
func (s *Store) ListUsers(ctx context.Context, filter UserListFilter) ([]User, int64, error) {
	conditions := []string{"1 = 1"}
	args := make([]any, 0, 6)
	if filter.Keyword != "" {
		conditions = append(conditions, "username LIKE ?")
		args = append(args, "%"+filter.Keyword+"%")
	}
	if filter.Status != nil {
		conditions = append(conditions, "status = ?")
		args = append(args, *filter.Status)
	}
	if filter.Role != nil {
		conditions = append(conditions, "role = ?")
		args = append(args, *filter.Role)
	}
	where := strings.Join(conditions, " AND ")

	var total int64
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM user WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `SELECT id, username, password_hash, role, status, token_version,
	                 submit_count, solved_count, last_login_at, created_at, updated_at
	            FROM user WHERE ` + where + ` ORDER BY id DESC LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), filter.PageSize, (filter.Page-1)*filter.PageSize)
	rows, err := s.DB.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	users := make([]User, 0, filter.PageSize)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		users = append(users, user)
	}
	return users, total, rows.Err()
}
