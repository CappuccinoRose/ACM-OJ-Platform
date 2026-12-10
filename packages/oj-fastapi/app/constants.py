"""对外枚举、错误码与限制常量。

数值逐项对齐 packages/oj-common/constants/constants.yaml 与
packages/oj-go/internal/constants；不在契约之外新增任何状态或错误码。
"""

# 提交状态数据库值：顺序即对外枚举顺序。
STATUS_PENDING = 0
STATUS_JUDGING = 1
STATUS_ACCEPTED = 2
STATUS_WRONG_ANSWER = 3
STATUS_TIME_LIMIT_EXCEEDED = 4
STATUS_MEMORY_LIMIT_EXCEEDED = 5
STATUS_RUNTIME_ERROR = 6
STATUS_COMPILE_ERROR = 7

SUBMISSION_STATUS_NAMES = {
    STATUS_PENDING: "PENDING",
    STATUS_JUDGING: "JUDGING",
    STATUS_ACCEPTED: "ACCEPTED",
    STATUS_WRONG_ANSWER: "WRONG_ANSWER",
    STATUS_TIME_LIMIT_EXCEEDED: "TIME_LIMIT_EXCEEDED",
    STATUS_MEMORY_LIMIT_EXCEEDED: "MEMORY_LIMIT_EXCEEDED",
    STATUS_RUNTIME_ERROR: "RUNTIME_ERROR",
    STATUS_COMPILE_ERROR: "COMPILE_ERROR",
}

SUBMISSION_STATUS_DB = {name: value for value, name in SUBMISSION_STATUS_NAMES.items()}

# 题目状态数据库值。
PROBLEM_DRAFT = 0
PROBLEM_PUBLISHED = 1
PROBLEM_UNPUBLISHED = 2

PROBLEM_STATUS_NAMES = {
    PROBLEM_DRAFT: "DRAFT",
    PROBLEM_PUBLISHED: "PUBLISHED",
    PROBLEM_UNPUBLISHED: "UNPUBLISHED",
}
PROBLEM_STATUS_DB = {name: value for value, name in PROBLEM_STATUS_NAMES.items()}

# 用户角色与状态。
ROLE_USER = 0
ROLE_ADMIN = 1
USER_ACTIVE = 1
USER_DISABLED = 2

# 难度数据库值。
DIFFICULTY_EASY = 1
DIFFICULTY_MEDIUM = 2
DIFFICULTY_HARD = 3

DIFFICULTY_NAMES = {
    DIFFICULTY_EASY: "EASY",
    DIFFICULTY_MEDIUM: "MEDIUM",
    DIFFICULTY_HARD: "HARD",
}
DIFFICULTY_DB = {name: value for value, name in DIFFICULTY_NAMES.items()}

# 业务错误码。
CODE_OK = 0
CODE_INVALID_PARAM = 10001
CODE_CODE_TOO_LONG = 10002
CODE_UNSUPPORTED_LANG = 10003
CODE_TOO_MANY_REQUESTS = 10004
CODE_IDEMPOTENCY_MISSING = 10005
CODE_TEST_CASE_INVALID = 10006

CODE_UNAUTHENTICATED = 20001
CODE_TOKEN_VERSION_STALE = 20002
CODE_BAD_CREDENTIALS = 20003
CODE_ACCOUNT_DISABLED = 20004
CODE_ADMIN_REQUIRED = 20005

CODE_NOT_FOUND = 30001
CODE_STATE_CONFLICT = 30002
CODE_VERSION_CONFLICT = 30003
CODE_IDEM_OWNED_BY_OTHER = 30004
CODE_NAME_EXISTS = 30005

CODE_JUDGE_UNAVAILABLE = 40001
CODE_INTERNAL = 90001

# 业务码固定 HTTP 类别与中文文案，unknown 按内部错误处理。
ERROR_INFOS = {
    CODE_OK: (200, "成功"),
    CODE_INVALID_PARAM: (400, "参数缺失或格式错误"),
    CODE_CODE_TOO_LONG: (400, "代码超长"),
    CODE_UNSUPPORTED_LANG: (400, "语言不支持"),
    CODE_TOO_MANY_REQUESTS: (429, "请求过于频繁"),
    CODE_IDEMPOTENCY_MISSING: (400, "幂等键缺失"),
    CODE_TEST_CASE_INVALID: (400, "用例数量或体积不符合要求"),
    CODE_UNAUTHENTICATED: (401, "未登录或令牌过期"),
    CODE_TOKEN_VERSION_STALE: (401, "令牌版本失效"),
    CODE_BAD_CREDENTIALS: (401, "用户名或密码错误"),
    CODE_ACCOUNT_DISABLED: (403, "账号已禁用"),
    CODE_ADMIN_REQUIRED: (403, "无管理员权限"),
    CODE_NOT_FOUND: (404, "资源不存在"),
    CODE_STATE_CONFLICT: (409, "状态不允许该操作"),
    CODE_VERSION_CONFLICT: (409, "版本冲突"),
    CODE_IDEM_OWNED_BY_OTHER: (409, "幂等键归属他人"),
    CODE_NAME_EXISTS: (409, "名称已存在"),
    CODE_JUDGE_UNAVAILABLE: (503, "判题服务暂不可用"),
    CODE_INTERNAL: (500, "服务内部错误"),
}

# 关键限制常量，对齐 design.md §3.7。
CODE_MAX_BYTES = 65536
TEST_CASE_MAX_COUNT = 100
TEST_CASE_ITEM_MAX_BYTES = 65536
TEST_CASE_TOTAL_MAX_BYTES = 8388608
JUDGE_DETAIL_MAX_ITEMS = 50
ERROR_MESSAGE_MAX_CHARS = 512
PAGE_SIZE_DEFAULT = 20
PAGE_SIZE_MAX = 100
WS_TICKET_TTL_SECONDS = 60
SUBMIT_RATE_PER_SECOND = 1
MAX_BACKEND_REDELIVERY = 3
HEARTBEAT_INTERVAL_SECONDS = 30
HEARTBEAT_TTL_SECONDS = 90
JUDGE_TOTAL_TIMEOUT_MILLIS = 60000

# V1 固定语言白名单。
LANGUAGE_WHITELIST = ("c", "cpp", "java", "python", "go")

# ULID 对外编号正则。
ULID_PATTERN = r"^[0-9A-HJKMNP-TV-Z]{26}$"


def error_info(code: int) -> tuple[int, str]:
    """返回业务码固定 (HTTP, 中文文案)。"""

    return ERROR_INFOS.get(code, ERROR_INFOS[CODE_INTERNAL])


def submission_status_name(status: int) -> str:
    return SUBMISSION_STATUS_NAMES.get(status, "")


def is_terminal_submission(status: int) -> bool:
    return STATUS_ACCEPTED <= status <= STATUS_COMPILE_ERROR


def problem_status_name(status: int) -> str:
    return PROBLEM_STATUS_NAMES.get(status, "")


def difficulty_name(value: int) -> str:
    return DIFFICULTY_NAMES.get(value, "")


def user_role_name(role: int) -> str:
    return "ADMIN" if role == ROLE_ADMIN else "USER"


def user_status_name(status: int) -> str:
    return "DISABLED" if status == USER_DISABLED else "ACTIVE"


def task_stream(owner: str) -> str:
    return "judge:tasks:" + owner


def result_stream(owner: str) -> str:
    return "judge:results:" + owner


def task_group(owner: str) -> str:
    return "judge-workers-" + owner


def result_group(owner: str) -> str:
    return "result-workers-" + owner


def queued_set(owner: str) -> str:
    return "judge:queued:" + owner


def dlq_stream(owner: str) -> str:
    return "judge:results:dlq:" + owner


def heartbeat_key(submission_id: int) -> str:
    return "judge:heartbeat:" + str(submission_id)


def ws_channel(public_id: str) -> str:
    return "ws:submission:" + public_id
