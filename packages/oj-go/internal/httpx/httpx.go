// Package httpx 提供统一响应信封、错误写入、traceId 与公共参数解析。
package httpx

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/acm-oj/oj-go/internal/constants"
)

const traceHeader = "X-Trace-Id"

// Envelope 是 design.md §5.1 规定的统一响应结构。
type Envelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
	TraceID string `json:"traceId"`
}

// APIError 是业务错误；Data 用于 retryAfterMs、missingFields 等补充信息。
type APIError struct {
	Code int
	Data any
}

func (e *APIError) Error() string { return constants.Error(e.Code).Message }

// NewError 构造只带业务码的错误。
func NewError(code int) *APIError { return &APIError{Code: code} }

// NewErrorData 构造带补充数据的业务错误。
func NewErrorData(code int, data any) *APIError { return &APIError{Code: code, Data: data} }

// TraceID 生成或透传 traceId，并写入响应头。
func TraceID() gin.HandlerFunc {
	return func(c *gin.Context) {
		traceID := c.GetHeader(traceHeader)
		if !validTraceID(traceID) {
			traceID = newTraceID()
		}
		c.Set("traceId", traceID)
		c.Header(traceHeader, traceID)
		c.Next()
	}
}

// Recovery 捕获未预期 panic，按统一信封返回 90001。
func Recovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		Failed(c, constants.CodeInternal)
	})
}

// OK 返回 200 成功信封。
func OK(c *gin.Context, data any) {
	write(c, http.StatusOK, constants.CodeOK, "ok", data)
}

// Accepted 返回 202 受理信封。
func Accepted(c *gin.Context, data any) {
	write(c, http.StatusAccepted, constants.CodeOK, "accepted", data)
}

// Null 返回 200 + data:null，删除操作统一使用。
func Null(c *gin.Context) {
	write(c, http.StatusOK, constants.CodeOK, "ok", nil)
}

// Failed 按业务码固定 HTTP 类别与中文文案返回失败信封。
func Failed(c *gin.Context, code int) {
	write(c, constants.Error(code).HTTP, code, constants.Error(code).Message, nil)
}

// FailedData 返回带补充数据的失败信封。
func FailedData(c *gin.Context, code int, data any) {
	write(c, constants.Error(code).HTTP, code, constants.Error(code).Message, data)
}

// Abort 立即终止请求并写入业务错误。
func Abort(c *gin.Context, code int) {
	Failed(c, code)
	c.Abort()
}

// AbortData 立即终止请求并写入带补充数据的业务错误。
func AbortData(c *gin.Context, code int, data any) {
	FailedData(c, code, data)
	c.Abort()
}

func write(c *gin.Context, httpStatus, code int, message string, data any) {
	c.JSON(httpStatus, Envelope{
		Code:    code,
		Message: message,
		Data:    data,
		TraceID: Trace(c),
	})
}

// Trace 返回当前请求的 traceId；缺失时即时生成。
func Trace(c *gin.Context) string {
	if value, ok := c.Get("traceId"); ok {
		if traceID, ok := value.(string); ok && traceID != "" {
			return traceID
		}
	}
	traceID := newTraceID()
	c.Set("traceId", traceID)
	return traceID
}

// FormatTime 输出 RFC3339 带时区、毫秒精度。
func FormatTime(t time.Time) string {
	return t.In(TimeLocation).Format("2006-01-02T15:04:05.000Z07:00")
}

// FormatTimePtr 可选时间格式化。
func FormatTimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	value := FormatTime(*t)
	return &value
}

// TimeLocation 对外统一使用东八区。
var TimeLocation = loadLocation()

func loadLocation() *time.Location {
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("CST", 8*3600)
}

// ParsePage 解析偏移分页；越界不报错，交由查询返回空列表。
func ParsePage(c *gin.Context, defaultSize, maxSize int) (page, pageSize int) {
	page = 1
	pageSize = defaultSize
	if raw := c.Query("page"); raw != "" {
		if value, err := strconv.Atoi(raw); err == nil && value >= 1 {
			page = value
		}
	}
	if raw := c.Query("pageSize"); raw != "" {
		if value, err := strconv.Atoi(raw); err == nil && value >= 1 {
			if value > maxSize {
				value = maxSize
			}
			pageSize = value
		}
	}
	return page, pageSize
}

// ParseInt64Query 解析正整数查询参数。
func ParseInt64Query(c *gin.Context, key string) (int64, bool, error) {
	raw := c.Query(key)
	if raw == "" {
		return 0, false, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 1 {
		return 0, true, errors.New("invalid " + key)
	}
	return value, true, nil
}

// ParseTimeQuery 解析 RFC3339 查询时间。
func ParseTimeQuery(c *gin.Context, key string) (*time.Time, error) {
	raw := c.Query(key)
	if raw == "" {
		return nil, nil
	}
	value, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, err
	}
	return &value, nil
}

// ValidLanguage 校验语言白名单。
func ValidLanguage(language string) bool { return constants.LanguageWhitelist[language] }

// Trim 去除首尾空白，用于用户名、标签名。
func Trim(value string) string { return strings.TrimSpace(value) }

// DecodeJSON 严格解码请求体：拒绝未知字段与超大请求体。
func DecodeJSON(c *gin.Context, dst any) error {
	decoder := json.NewDecoder(io.LimitReader(c.Request.Body, 32<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("unexpected trailing json")
	}
	return nil
}

func validTraceID(value string) bool {
	if len(value) != 32 {
		return false
	}
	for _, ch := range value {
		if !(ch >= '0' && ch <= '9') && !(ch >= 'a' && ch <= 'f') {
			return false
		}
	}
	return true
}

func newTraceID() string {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return strings.Repeat("0", 32)
	}
	return hex.EncodeToString(buffer)
}
