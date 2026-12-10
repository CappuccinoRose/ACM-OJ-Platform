// Package store 只读访问 oj_judge.test_case，并提供只读账号授权自检。
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// TestCase 是一条评测用例；正文只允许留在引擎内存与容器工作目录。
type TestCase struct {
	CaseNo int64
	Input  string
	Output string
}

// 用例集上限，对齐 design.md §3.7，防止异常数据撑爆引擎内存。
const (
	ItemMaxBytes  = 65536
	TotalMaxBytes = 8388608
)

// ErrCasesUnavailable 表示按版本取不到完整用例集；调用方必须判系统异常，不得降级。
var ErrCasesUnavailable = errors.New("test cases unavailable for requested version")

// Source 是按题目与版本一次取齐用例的数据源。
type Source interface {
	Fetch(ctx context.Context, problemID, version int64) ([]TestCase, error)
}

// Reader 先读只读副本，空/不足时最多等待 300ms 重试一次，再读主库。
// 任何情况下都不会改用“最新版本”。
type Reader struct {
	Replica    Source
	Primary    Source
	RetryDelay time.Duration
}

// Load 按 problemID+caseVersion 取齐 want 条用例。
func (r *Reader) Load(ctx context.Context, problemID, version int64, want int) ([]TestCase, error) {
	if want <= 0 {
		return nil, ErrCasesUnavailable
	}
	delay := r.RetryDelay
	if delay <= 0 || delay > 300*time.Millisecond {
		delay = 300 * time.Millisecond
	}

	cases, ok := r.try(ctx, r.Replica, problemID, version, want)
	if ok {
		return cases, nil
	}

	// 副本可能落后：等待不超过 300ms 后重试一次，仍不满足则改读主库。
	if err := sleepContext(ctx, delay); err != nil {
		return nil, err
	}
	cases, ok = r.try(ctx, r.Replica, problemID, version, want)
	if ok {
		return cases, nil
	}

	cases, ok = r.try(ctx, r.Primary, problemID, version, want)
	if ok {
		return cases, nil
	}
	return nil, ErrCasesUnavailable
}

func (r *Reader) try(
	ctx context.Context,
	source Source,
	problemID, version int64,
	want int,
) ([]TestCase, bool) {
	if source == nil {
		return nil, false
	}
	cases, err := source.Fetch(ctx, problemID, version)
	if err != nil {
		return nil, false
	}
	if err := validateCases(cases, want); err != nil {
		return nil, false
	}
	return cases, true
}

// validateCases 要求数量与受理快照完全一致，且 case_no 从 1 连续递增。
func validateCases(cases []TestCase, want int) error {
	if len(cases) != want {
		return fmt.Errorf("case count %d != %d", len(cases), want)
	}
	total := 0
	for index, item := range cases {
		if item.CaseNo != int64(index+1) {
			return fmt.Errorf("case sequence gap at %d", index+1)
		}
		if len(item.Input) > ItemMaxBytes || len(item.Output) > ItemMaxBytes {
			return errors.New("case item exceeds size limit")
		}
		total += len(item.Input) + len(item.Output)
	}
	if total > TotalMaxBytes {
		return errors.New("case set exceeds total size limit")
	}
	return nil
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// VerifyGrants 校验只读账号授权：不得有业务库权限，不得有任何写权限。
// 输入为 MySQL `SHOW GRANTS FOR CURRENT_USER` 的原始行。
func VerifyGrants(grants []string) error {
	hasRead := false
	for _, raw := range grants {
		line := strings.ToUpper(strings.TrimSpace(raw))
		if line == "" {
			continue
		}
		if strings.Contains(line, " ON `OJ`.") {
			return errors.New("engine account must not access business schema oj")
		}
		if strings.Contains(line, " ON OJ.") {
			return errors.New("engine account must not access business schema oj")
		}
		if strings.Contains(line, "ON *.*") && !strings.Contains(line, "USAGE ON *.*") {
			return errors.New("engine account must not hold global privileges")
		}
		for _, forbidden := range []string{
			"ALL PRIVILEGES", "INSERT", "UPDATE", "DELETE", "CREATE", "DROP",
			"ALTER", "INDEX", "REFERENCES", "GRANT OPTION", "TRIGGER", "EXECUTE",
		} {
			if strings.Contains(line, forbidden) {
				return fmt.Errorf("engine account has write privilege: %s", forbidden)
			}
		}
		if strings.Contains(line, "SELECT") &&
			strings.Contains(line, "`OJ_JUDGE`") && strings.Contains(line, "`TEST_CASE`") {
			hasRead = true
		}
	}
	if !hasRead {
		return errors.New("engine account lacks SELECT on oj_judge.test_case")
	}
	return nil
}
