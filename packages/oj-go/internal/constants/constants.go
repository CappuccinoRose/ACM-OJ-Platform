// Package constants 固定 oj-go 对外的枚举、错误码与限制口径。
// 数值逐项对齐 packages/oj-common/constants/constants.yaml 与 design.md §5.4/§5.5。
// 生成器接入前，这里只做只读消费，不新增任何契约之外的状态或错误码。
package constants

// 提交状态数据库值；对外字符串与之顺序一一对应。
const (
	SubmitPending uint8 = iota
	SubmitJudging
	SubmitAccepted
	SubmitWrongAnswer
	SubmitTimeLimitExceeded
	SubmitMemoryLimitExceeded
	SubmitRuntimeError
	SubmitCompileError
)

// 题目状态数据库值。
const (
	ProblemDraft uint8 = iota
	ProblemPublished
	ProblemUnpublished
)

// 用户角色与状态数据库值。
const (
	RoleUser  uint8 = 0
	RoleAdmin uint8 = 1

	UserActive   uint8 = 1
	UserDisabled uint8 = 2
)

// 难度数据库值。
const (
	DifficultyEasy   uint8 = 1
	DifficultyMedium uint8 = 2
	DifficultyHard   uint8 = 3
)

// 业务错误码。
const (
	CodeOK                 = 0
	CodeInvalidParam       = 10001
	CodeCodeTooLong        = 10002
	CodeUnsupportedLang    = 10003
	CodeTooManyRequests    = 10004
	CodeIdempotencyMissing = 10005
	CodeTestCaseInvalid    = 10006

	CodeUnauthenticated   = 20001
	CodeTokenVersionStale = 20002
	CodeBadCredentials    = 20003
	CodeAccountDisabled   = 20004
	CodeAdminRequired     = 20005

	CodeNotFound         = 30001
	CodeStateConflict    = 30002
	CodeVersionConflict  = 30003
	CodeIdemOwnedByOther = 30004
	CodeNameExists       = 30005

	CodeJudgeUnavailable = 40001
	CodeInternal         = 90001
)

// ErrorInfo 描述业务码对应的 HTTP 类别与可直接展示的中文文案。
type ErrorInfo struct {
	HTTP    int
	Message string
}

var errorInfos = map[int]ErrorInfo{
	CodeOK:                 {HTTP: 200, Message: "ok"},
	CodeInvalidParam:       {HTTP: 400, Message: "参数缺失或格式错误"},
	CodeCodeTooLong:        {HTTP: 400, Message: "代码超长"},
	CodeUnsupportedLang:    {HTTP: 400, Message: "语言不支持"},
	CodeTooManyRequests:    {HTTP: 429, Message: "请求过于频繁"},
	CodeIdempotencyMissing: {HTTP: 400, Message: "幂等键缺失"},
	CodeTestCaseInvalid:    {HTTP: 400, Message: "用例数量或体积不符合要求"},
	CodeUnauthenticated:    {HTTP: 401, Message: "未登录或令牌过期"},
	CodeTokenVersionStale:  {HTTP: 401, Message: "令牌版本失效"},
	CodeBadCredentials:     {HTTP: 401, Message: "用户名或密码错误"},
	CodeAccountDisabled:    {HTTP: 403, Message: "账号已禁用"},
	CodeAdminRequired:      {HTTP: 403, Message: "无管理员权限"},
	CodeNotFound:           {HTTP: 404, Message: "资源不存在"},
	CodeStateConflict:      {HTTP: 409, Message: "状态不允许该操作"},
	CodeVersionConflict:    {HTTP: 409, Message: "版本冲突"},
	CodeIdemOwnedByOther:   {HTTP: 409, Message: "幂等键归属他人"},
	CodeNameExists:         {HTTP: 409, Message: "名称已存在"},
	CodeJudgeUnavailable:   {HTTP: 503, Message: "判题服务暂不可用"},
	CodeInternal:           {HTTP: 500, Message: "服务内部错误"},
}

// Error 返回业务码固定口径；未知码按内部错误处理。
func Error(code int) ErrorInfo {
	if info, ok := errorInfos[code]; ok {
		return info
	}
	return errorInfos[CodeInternal]
}

// SubmissionStatusName 数据库微整型转对外字符串。
func SubmissionStatusName(status uint8) string {
	switch status {
	case SubmitPending:
		return "PENDING"
	case SubmitJudging:
		return "JUDGING"
	case SubmitAccepted:
		return "ACCEPTED"
	case SubmitWrongAnswer:
		return "WRONG_ANSWER"
	case SubmitTimeLimitExceeded:
		return "TIME_LIMIT_EXCEEDED"
	case SubmitMemoryLimitExceeded:
		return "MEMORY_LIMIT_EXCEEDED"
	case SubmitRuntimeError:
		return "RUNTIME_ERROR"
	case SubmitCompileError:
		return "COMPILE_ERROR"
	default:
		return ""
	}
}

// SubmissionStatusDB 对外字符串转数据库微整型；ok=false 表示非法枚举。
func SubmissionStatusDB(name string) (uint8, bool) {
	switch name {
	case "PENDING":
		return SubmitPending, true
	case "JUDGING":
		return SubmitJudging, true
	case "ACCEPTED":
		return SubmitAccepted, true
	case "WRONG_ANSWER":
		return SubmitWrongAnswer, true
	case "TIME_LIMIT_EXCEEDED":
		return SubmitTimeLimitExceeded, true
	case "MEMORY_LIMIT_EXCEEDED":
		return SubmitMemoryLimitExceeded, true
	case "RUNTIME_ERROR":
		return SubmitRuntimeError, true
	case "COMPILE_ERROR":
		return SubmitCompileError, true
	default:
		return 0, false
	}
}

// IsTerminalSubmission 判断是否六个终态之一。
func IsTerminalSubmission(status uint8) bool {
	return status >= SubmitAccepted && status <= SubmitCompileError
}

// ProblemStatusName 数据库微整型转对外字符串。
func ProblemStatusName(status uint8) string {
	switch status {
	case ProblemDraft:
		return "DRAFT"
	case ProblemPublished:
		return "PUBLISHED"
	case ProblemUnpublished:
		return "UNPUBLISHED"
	default:
		return ""
	}
}

// ProblemStatusDB 对外字符串转数据库微整型。
func ProblemStatusDB(name string) (uint8, bool) {
	switch name {
	case "DRAFT":
		return ProblemDraft, true
	case "PUBLISHED":
		return ProblemPublished, true
	case "UNPUBLISHED":
		return ProblemUnpublished, true
	default:
		return 0, false
	}
}

// DifficultyName 数据库微整型转对外字符串。
func DifficultyName(value uint8) string {
	switch value {
	case DifficultyEasy:
		return "EASY"
	case DifficultyMedium:
		return "MEDIUM"
	case DifficultyHard:
		return "HARD"
	default:
		return ""
	}
}

// DifficultyDB 对外字符串转数据库微整型。
func DifficultyDB(name string) (uint8, bool) {
	switch name {
	case "EASY":
		return DifficultyEasy, true
	case "MEDIUM":
		return DifficultyMedium, true
	case "HARD":
		return DifficultyHard, true
	default:
		return 0, false
	}
}

// UserRoleName 角色数据库值转对外字符串。
func UserRoleName(role uint8) string {
	if role == RoleAdmin {
		return "ADMIN"
	}
	return "USER"
}

// UserStatusName 用户状态数据库值转对外字符串。
func UserStatusName(status uint8) string {
	if status == UserDisabled {
		return "DISABLED"
	}
	return "ACTIVE"
}

// UserStatusDB 对外字符串转用户状态数据库值。
func UserStatusDB(name string) (uint8, bool) {
	switch name {
	case "ACTIVE":
		return UserActive, true
	case "DISABLED":
		return UserDisabled, true
	default:
		return 0, false
	}
}

// LanguageWhitelist V1 固定的五种语言。
var LanguageWhitelist = map[string]bool{
	"c": true, "cpp": true, "java": true, "python": true, "go": true,
}

// 关键限制常量，对齐 design.md §3.7。
const (
	CodeMaxBytes            = 65536
	TestCaseMaxCount        = 100
	TestCaseItemMaxBytes    = 65536
	TestCaseTotalMaxBytes   = 8388608
	JudgeDetailMaxItems     = 50
	ErrorMessageMaxChars    = 512
	PageSizeDefault         = 20
	PageSizeMax             = 100
	WSTicketTTLSeconds      = 60
	SubmitRatePerSecond     = 1
	MaxBackendRedelivery    = 3
	HeartbeatTTLSeconds     = 90
	HeartbeatIntervalSec    = 30
	JudgeTotalTimeoutMillis = 60000
)

// 队列键，对齐 packages/oj-common/proto/messages.md。
func TaskStream(owner string) string   { return "judge:tasks:" + owner }
func ResultStream(owner string) string { return "judge:results:" + owner }
func TaskGroup(owner string) string    { return "judge-workers-" + owner }
func ResultGroup(owner string) string  { return "result-workers-" + owner }
func QueuedSet(owner string) string    { return "judge:queued:" + owner }
func WSChannel(publicID string) string { return "ws:submission:" + publicID }
