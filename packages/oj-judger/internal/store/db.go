package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/acm-oj/oj-judger/internal/config"
)

// 固定查询：必须同时带 problem_id 与 case_version，杜绝“最新版本”兜底。
const selectCasesSQL = `
SELECT case_no, input_data, output_data
FROM test_case
WHERE problem_id = ? AND case_version = ?
ORDER BY case_no`

// MySQLSource 用只读账号读取完整用例集。
type MySQLSource struct {
	db *sql.DB
}

// Open 打开一条只读判题库连接；账号与库名由 config 校验固定。
func Open(cfg config.DBConfig) (*sql.DB, error) {
	mysqlCfg := mysql.NewConfig()
	mysqlCfg.User = cfg.User
	mysqlCfg.Passwd = cfg.Password
	mysqlCfg.Net = "tcp"
	mysqlCfg.Addr = fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	mysqlCfg.DBName = cfg.Name
	mysqlCfg.Timeout = 3 * time.Second
	mysqlCfg.ReadTimeout = 5 * time.Second
	mysqlCfg.WriteTimeout = 5 * time.Second
	mysqlCfg.Params = map[string]string{"charset": "utf8mb4"}

	db, err := sql.Open("mysql", mysqlCfg.FormatDSN())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(cfg.MaxOpen)
	db.SetMaxIdleConns(cfg.MaxOpen)
	db.SetConnMaxLifetime(5 * time.Minute)
	return db, nil
}

// NewMySQLSource 包装数据库连接。
func NewMySQLSource(db *sql.DB) *MySQLSource {
	return &MySQLSource{db: db}
}

// Fetch 按题目与版本一次取齐用例。
func (s *MySQLSource) Fetch(ctx context.Context, problemID, version int64) ([]TestCase, error) {
	rows, err := s.db.QueryContext(ctx, selectCasesSQL, problemID, version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cases := make([]TestCase, 0, 16)
	for rows.Next() {
		var item TestCase
		if err := rows.Scan(&item.CaseNo, &item.Input, &item.Output); err != nil {
			return nil, err
		}
		cases = append(cases, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return cases, nil
}

// QueryGrants 读取当前账号授权，用于启动时只读自检。
func QueryGrants(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, "SHOW GRANTS FOR CURRENT_USER")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var grants []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, err
		}
		grants = append(grants, line)
	}
	return grants, rows.Err()
}
