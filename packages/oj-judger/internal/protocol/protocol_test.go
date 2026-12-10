package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

func validTask() Task {
	return Task{
		SchemaVersion: 1,
		SubmissionID:  100,
		PublicID:      "01J8ZQ7K3M4N5P6Q7R8S9T0V1W",
		ProblemID:     1,
		UserID:        2,
		Owner:         "go",
		Language:      "cpp",
		Code:          "int main(){}",
		TimeLimitMs:   1000,
		MemoryLimitMb: 256,
		CaseVersion:   7,
		CaseCount:     2,
		TraceID:       "trace",
	}
}

func TestTaskValidate(t *testing.T) {
	owners := map[string]bool{"go": true, "spring": true, "fastapi": true}
	if err := validTask().Validate(owners); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Task){
		"schema":   func(task *Task) { task.SchemaVersion = 2 },
		"owner":    func(task *Task) { task.Owner = "unknown" },
		"language": func(task *Task) { task.Language = "rust" },
		"code":     func(task *Task) { task.Code = "" },
		"count":    func(task *Task) { task.CaseCount = 0 },
		"trace":    func(task *Task) { task.TraceID = "" },
	} {
		task := validTask()
		mutate(&task)
		if err := task.Validate(owners); err == nil {
			t.Errorf("%s should be rejected", name)
		}
	}
}

func TestTaskJSONMatchesContract(t *testing.T) {
	raw, err := json.Marshal(validTask())
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, field := range []string{
		`"schemaVersion"`, `"submissionId"`, `"publicId"`, `"problemId"`, `"userId"`,
		`"owner"`, `"language"`, `"code"`, `"timeLimitMs"`, `"memoryLimitMb"`,
		`"caseVersion"`, `"caseCount"`, `"traceId"`, `"enqueuedAt"`,
	} {
		if !strings.Contains(text, field) {
			t.Errorf("missing contract field %s", field)
		}
	}
}

func TestOnlySixTerminalStatuses(t *testing.T) {
	for _, status := range []string{
		StatusAccepted, StatusWrongAnswer, StatusTimeLimitExceeded,
		StatusMemoryLimitExceeded, StatusRuntimeError, StatusCompileError,
	} {
		if !IsTerminal(status) {
			t.Errorf("%s should be terminal", status)
		}
	}
	for _, status := range []string{"PENDING", "JUDGING", ""} {
		if IsTerminal(status) {
			t.Errorf("%s must not be published by engine", status)
		}
	}
}
