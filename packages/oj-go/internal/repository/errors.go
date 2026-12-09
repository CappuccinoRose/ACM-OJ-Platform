package repository

import "errors"

// 数据访问层错误，供上层映射为业务码。
var (
	ErrNotFound  = errors.New("repository: not found")
	ErrDuplicate = errors.New("repository: duplicate")
	ErrStale     = errors.New("repository: stale version")
)
