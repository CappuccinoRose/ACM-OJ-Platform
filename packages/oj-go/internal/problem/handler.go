// Package problem 负责题目浏览、管理与用例整体覆盖。
package problem

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/acm-oj/oj-go/internal/auth"
	"github.com/acm-oj/oj-go/internal/config"
	"github.com/acm-oj/oj-go/internal/constants"
	"github.com/acm-oj/oj-go/internal/dto"
	"github.com/acm-oj/oj-go/internal/httpx"
	"github.com/acm-oj/oj-go/internal/repository"
)

// Handler 提供题目与标签接口。
type Handler struct {
	store *repository.Store
	cfg   config.Config
}

// NewHandler 构造 problem 模块。
func NewHandler(store *repository.Store, cfg config.Config) *Handler {
	return &Handler{store: store, cfg: cfg}
}

type nullableString struct {
	Set   bool
	Value *string
}

func (n *nullableString) UnmarshalJSON(data []byte) error {
	n.Set = true
	if string(data) == "null" {
		n.Value = nil
		return nil
	}
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	n.Value = &value
	return nil
}

type problemUpsertRequest struct {
	Title         string         `json:"title"`
	Difficulty    string         `json:"difficulty"`
	Description   string         `json:"description"`
	InputDesc     nullableString `json:"inputDesc"`
	OutputDesc    nullableString `json:"outputDesc"`
	SampleInput   nullableString `json:"sampleInput"`
	SampleOutput  nullableString `json:"sampleOutput"`
	Hint          nullableString `json:"hint"`
	TimeLimitMs   *int64         `json:"timeLimitMs"`
	MemoryLimitMb *int64         `json:"memoryLimitMb"`
	Version       *int64         `json:"version"`
}

// List 处理 GET /problems。
func (h *Handler) List(c *gin.Context) {
	page, pageSize := httpx.ParsePage(c, h.cfg.PageSizeDefault, h.cfg.PageSizeMax)
	filter := repository.ProblemListFilter{Page: page, PageSize: pageSize}

	admin := false
	if user, ok := auth.CurrentUser(c); ok {
		filter.UserID = user.ID
		admin = user.Role == constants.RoleAdmin
	}
	filter.Keyword = strings.TrimSpace(c.Query("keyword"))
	if len(filter.Keyword) > 100 {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	if raw := c.Query("difficulty"); raw != "" {
		value, valid := constants.DifficultyDB(raw)
		if !valid {
			httpx.Failed(c, constants.CodeInvalidParam)
			return
		}
		filter.Difficulty = &value
	}
	if raw := c.Query("tagId"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value < 1 {
			httpx.Failed(c, constants.CodeInvalidParam)
			return
		}
		filter.TagID = &value
	}
	if raw := c.Query("status"); raw != "" && admin {
		value, valid := constants.ProblemStatusDB(raw)
		if !valid {
			httpx.Failed(c, constants.CodeInvalidParam)
			return
		}
		filter.Status = &value
	}

	items, total, err := h.store.ListProblems(c.Request.Context(), filter, admin)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	summaries := make([]dto.ProblemSummary, 0, len(items))
	for _, item := range items {
		summaries = append(summaries, dto.FromProblemSummary(item))
	}
	httpx.OK(c, gin.H{"page": page, "pageSize": pageSize, "total": total, "items": summaries})
}

// Detail 处理 GET /problems/{id}。
func (h *Handler) Detail(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	userID := int64(0)
	admin := false
	if user, ok := auth.CurrentUser(c); ok {
		userID = user.ID
		admin = user.Role == constants.RoleAdmin
	}
	problem, err := h.store.GetProblemWithFavorite(c.Request.Context(), id, userID)
	if errors.Is(err, repository.ErrNotFound) {
		httpx.Failed(c, constants.CodeNotFound)
		return
	}
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	if !admin && problem.Status != constants.ProblemPublished {
		httpx.Failed(c, constants.CodeNotFound)
		return
	}
	if admin && problem.Status != constants.ProblemPublished {
		c.Header("Cache-Control", "no-store")
	}
	tags, err := h.store.LoadProblemTags(c.Request.Context(), problem.ID)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	problem.Tags = tags
	httpx.OK(c, dto.FromProblemDetail(problem))
}

// AdminCreate 处理 POST /admin/problems。
func (h *Handler) AdminCreate(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	var request problemUpsertRequest
	if err := httpx.DecodeJSON(c, &request); err != nil {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	problem, code := buildProblem(request, nil)
	if code != 0 {
		httpx.Failed(c, code)
		return
	}
	problem.CreatedBy = user.ID
	id, err := h.store.CreateProblem(c.Request.Context(), problem)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	created, err := h.store.GetProblem(c.Request.Context(), id)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	created.Tags = []repository.Tag{}
	httpx.OK(c, dto.FromProblemDetail(created))
}

// AdminUpdate 处理 PUT /admin/problems/{id}。
func (h *Handler) AdminUpdate(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	var request problemUpsertRequest
	if err := httpx.DecodeJSON(c, &request); err != nil {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	if request.Version == nil || *request.Version < 1 {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	existing, err := h.store.GetProblem(c.Request.Context(), id)
	if errors.Is(err, repository.ErrNotFound) {
		httpx.Failed(c, constants.CodeNotFound)
		return
	}
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	if existing.Version != *request.Version {
		httpx.Failed(c, constants.CodeVersionConflict)
		return
	}
	problem, code := buildProblem(request, &existing)
	if code != 0 {
		httpx.Failed(c, code)
		return
	}
	problem.ID = id
	problem.Version = *request.Version
	if err := h.store.UpdateProblem(c.Request.Context(), problem); err != nil {
		if errors.Is(err, repository.ErrStale) {
			httpx.Failed(c, constants.CodeVersionConflict)
			return
		}
		if errors.Is(err, repository.ErrNotFound) {
			httpx.Failed(c, constants.CodeNotFound)
			return
		}
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	updated, err := h.store.GetProblem(c.Request.Context(), id)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	tags, _ := h.store.LoadProblemTags(c.Request.Context(), id)
	updated.Tags = tags
	httpx.OK(c, dto.FromProblemDetail(updated))
}

func buildProblem(request problemUpsertRequest, existing *repository.Problem) (repository.Problem, int) {
	title := strings.TrimSpace(request.Title)
	if title == "" || len([]rune(title)) > 100 {
		return repository.Problem{}, constants.CodeInvalidParam
	}
	difficulty, valid := constants.DifficultyDB(request.Difficulty)
	if !valid {
		return repository.Problem{}, constants.CodeInvalidParam
	}
	if request.Description == "" {
		return repository.Problem{}, constants.CodeInvalidParam
	}
	problem := repository.Problem{
		Title:         title,
		Difficulty:    difficulty,
		Description:   request.Description,
		TimeLimitMs:   1000,
		MemoryLimitMb: 256,
	}
	if existing != nil {
		problem = *existing
		problem.Title = title
		problem.Difficulty = difficulty
		problem.Description = request.Description
	}
	if request.InputDesc.Set {
		problem.InputDesc = request.InputDesc.Value
	}
	if request.OutputDesc.Set {
		problem.OutputDesc = request.OutputDesc.Value
	}
	if request.SampleInput.Set {
		problem.SampleInput = request.SampleInput.Value
	}
	if request.SampleOutput.Set {
		problem.SampleOutput = request.SampleOutput.Value
	}
	if request.Hint.Set {
		problem.Hint = request.Hint.Value
	}
	if request.TimeLimitMs != nil {
		if *request.TimeLimitMs < 1 {
			return repository.Problem{}, constants.CodeInvalidParam
		}
		problem.TimeLimitMs = *request.TimeLimitMs
	}
	if request.MemoryLimitMb != nil {
		if *request.MemoryLimitMb < 1 {
			return repository.Problem{}, constants.CodeInvalidParam
		}
		problem.MemoryLimitMb = *request.MemoryLimitMb
	}
	return problem, 0
}

// AdminPublish 处理 POST /admin/problems/{id}/publish。
func (h *Handler) AdminPublish(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	problem, err := h.store.GetProblem(c.Request.Context(), id)
	if errors.Is(err, repository.ErrNotFound) {
		httpx.Failed(c, constants.CodeNotFound)
		return
	}
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	missing := missingFields(problem)
	if len(missing) > 0 {
		httpx.FailedData(c, constants.CodeStateConflict, gin.H{"missingFields": missing})
		return
	}
	if err := h.store.SetProblemStatus(c.Request.Context(), id, constants.ProblemPublished); err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.Null(c)
}

// AdminUnpublish 处理 POST /admin/problems/{id}/unpublish。
func (h *Handler) AdminUnpublish(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	problem, err := h.store.GetProblem(c.Request.Context(), id)
	if errors.Is(err, repository.ErrNotFound) {
		httpx.Failed(c, constants.CodeNotFound)
		return
	}
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	if problem.Status != constants.ProblemPublished {
		httpx.Failed(c, constants.CodeStateConflict)
		return
	}
	if err := h.store.SetProblemStatus(c.Request.Context(), id, constants.ProblemUnpublished); err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.Null(c)
}

// AdminDelete 处理 DELETE /admin/problems/{id}。
func (h *Handler) AdminDelete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.store.SoftDeleteProblem(c.Request.Context(), id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			httpx.Failed(c, constants.CodeNotFound)
			return
		}
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.Null(c)
}

func missingFields(problem repository.Problem) []string {
	missing := make([]string, 0, 8)
	if strings.TrimSpace(problem.Title) == "" {
		missing = append(missing, "title")
	}
	if strings.TrimSpace(problem.Description) == "" {
		missing = append(missing, "description")
	}
	if problem.InputDesc == nil || strings.TrimSpace(*problem.InputDesc) == "" {
		missing = append(missing, "inputDesc")
	}
	if problem.OutputDesc == nil || strings.TrimSpace(*problem.OutputDesc) == "" {
		missing = append(missing, "outputDesc")
	}
	if problem.SampleInput == nil || strings.TrimSpace(*problem.SampleInput) == "" {
		missing = append(missing, "sampleInput")
	}
	if problem.SampleOutput == nil || strings.TrimSpace(*problem.SampleOutput) == "" {
		missing = append(missing, "sampleOutput")
	}
	if problem.TimeLimitMs < 1 {
		missing = append(missing, "timeLimitMs")
	}
	if problem.MemoryLimitMb < 1 {
		missing = append(missing, "memoryLimitMb")
	}
	if problem.CaseCount < 1 {
		missing = append(missing, "cases")
	}
	return missing
}

type testCaseItem struct {
	CaseNo int64  `json:"caseNo"`
	Input  string `json:"input"`
	Output string `json:"output"`
}

type testCaseRequest struct {
	Cases []testCaseItem `json:"cases"`
}

// AdminReplaceTestCases 处理 PUT /admin/problems/{id}/testcases。
func (h *Handler) AdminReplaceTestCases(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var request testCaseRequest
	if err := httpx.DecodeJSON(c, &request); err != nil {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	if len(request.Cases) < 1 || len(request.Cases) > constants.TestCaseMaxCount {
		httpx.Failed(c, constants.CodeTestCaseInvalid)
		return
	}
	seen := make(map[int64]bool, len(request.Cases))
	cases := make([]repository.TestCaseInput, 0, len(request.Cases))
	var totalBytes int64
	for _, item := range request.Cases {
		if item.CaseNo < 1 || item.CaseNo > constants.TestCaseMaxCount || seen[item.CaseNo] {
			httpx.Failed(c, constants.CodeTestCaseInvalid)
			return
		}
		seen[item.CaseNo] = true
		if len(item.Input) > constants.TestCaseItemMaxBytes || len(item.Output) > constants.TestCaseItemMaxBytes {
			httpx.Failed(c, constants.CodeTestCaseInvalid)
			return
		}
		totalBytes += int64(len(item.Input) + len(item.Output))
		cases = append(cases, repository.TestCaseInput{CaseNo: item.CaseNo, Input: item.Input, Output: item.Output})
	}
	if totalBytes > constants.TestCaseTotalMaxBytes {
		httpx.Failed(c, constants.CodeTestCaseInvalid)
		return
	}
	updated, err := h.store.ReplaceTestCases(c.Request.Context(), id, cases, totalBytes)
	if errors.Is(err, repository.ErrNotFound) {
		httpx.Failed(c, constants.CodeNotFound)
		return
	}
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.OK(c, dto.TestCaseMeta{
		CaseVersion: updated.CaseVersion,
		CaseCount:   updated.CaseCount,
		CaseBytes:   updated.CaseBytes,
		UpdatedAt:   httpx.FormatTimePtr(updated.CaseUpdatedAt),
	})
}

// AdminTestCaseMeta 处理 GET /admin/problems/{id}/testcases/meta。
func (h *Handler) AdminTestCaseMeta(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	problem, err := h.store.GetProblem(c.Request.Context(), id)
	if errors.Is(err, repository.ErrNotFound) {
		httpx.Failed(c, constants.CodeNotFound)
		return
	}
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.OK(c, dto.TestCaseMeta{
		CaseVersion: problem.CaseVersion,
		CaseCount:   problem.CaseCount,
		CaseBytes:   problem.CaseBytes,
		UpdatedAt:   httpx.FormatTimePtr(problem.CaseUpdatedAt),
	})
}

// Tags 处理 GET /tags。
func (h *Handler) Tags(c *gin.Context) {
	tags, err := h.store.ListTags(c.Request.Context())
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	items := make([]dto.Tag, 0, len(tags))
	for _, tag := range tags {
		items = append(items, dto.FromTag(tag))
	}
	httpx.OK(c, items)
}

type tagRequest struct {
	Name string `json:"name"`
}

// AdminCreateTag 处理 POST /admin/tags。
func (h *Handler) AdminCreateTag(c *gin.Context) {
	var request tagRequest
	if err := httpx.DecodeJSON(c, &request); err != nil {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	name := strings.TrimSpace(request.Name)
	if name == "" || len([]rune(name)) > 32 {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	id, err := h.store.CreateTag(c.Request.Context(), name)
	if errors.Is(err, repository.ErrDuplicate) {
		httpx.Failed(c, constants.CodeNameExists)
		return
	}
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	tag, err := h.store.GetTag(c.Request.Context(), id)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.OK(c, dto.FromTag(tag))
}

// AdminRenameTag 处理 PUT /admin/tags/{id}。
func (h *Handler) AdminRenameTag(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var request tagRequest
	if err := httpx.DecodeJSON(c, &request); err != nil {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	name := strings.TrimSpace(request.Name)
	if name == "" || len([]rune(name)) > 32 {
		httpx.Failed(c, constants.CodeInvalidParam)
		return
	}
	if err := h.store.RenameTag(c.Request.Context(), id, name); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			httpx.Failed(c, constants.CodeNameExists)
			return
		}
		if errors.Is(err, repository.ErrNotFound) {
			httpx.Failed(c, constants.CodeNotFound)
			return
		}
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	tag, err := h.store.GetTag(c.Request.Context(), id)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.OK(c, dto.FromTag(tag))
}

// AdminDeleteTag 处理 DELETE /admin/tags/{id}。
func (h *Handler) AdminDeleteTag(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.store.DeleteTag(c.Request.Context(), id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			httpx.Failed(c, constants.CodeNotFound)
			return
		}
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.Null(c)
}

func parseID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		httpx.Failed(c, constants.CodeInvalidParam)
		return 0, false
	}
	return id, true
}
