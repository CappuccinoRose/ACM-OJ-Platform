package constants

import "testing"

func TestSubmissionStatusRoundTrip(t *testing.T) {
	names := []string{
		"PENDING", "JUDGING", "ACCEPTED", "WRONG_ANSWER", "TIME_LIMIT_EXCEEDED",
		"MEMORY_LIMIT_EXCEEDED", "RUNTIME_ERROR", "COMPILE_ERROR",
	}
	for index, name := range names {
		value, ok := SubmissionStatusDB(name)
		if !ok || int(value) != index {
			t.Fatalf("status %s -> %d, ok=%v", name, value, ok)
		}
		if got := SubmissionStatusName(value); got != name {
			t.Fatalf("status %d -> %s, want %s", value, got, name)
		}
	}
	if _, ok := SubmissionStatusDB("UNKNOWN"); ok {
		t.Fatal("unknown status should not be accepted")
	}
	if IsTerminalSubmission(SubmitPending) || IsTerminalSubmission(SubmitJudging) {
		t.Fatal("pending/judging must not be terminal")
	}
	if !IsTerminalSubmission(SubmitCompileError) {
		t.Fatal("compile error must be terminal")
	}
}

func TestErrorHTTPMapping(t *testing.T) {
	cases := map[int]int{
		CodeInvalidParam:     400,
		CodeTooManyRequests:  429,
		CodeUnauthenticated:  401,
		CodeAdminRequired:    403,
		CodeNotFound:         404,
		CodeStateConflict:    409,
		CodeJudgeUnavailable: 503,
		CodeInternal:         500,
	}
	for code, expected := range cases {
		if actual := Error(code).HTTP; actual != expected {
			t.Fatalf("code %d HTTP = %d, want %d", code, actual, expected)
		}
	}
	if Error(999999).HTTP != 500 {
		t.Fatal("unknown error code should map to 500")
	}
}

func TestProblemAndUserEnums(t *testing.T) {
	if status, ok := ProblemStatusDB("PUBLISHED"); !ok || status != ProblemPublished {
		t.Fatal("problem status mapping broken")
	}
	if difficulty, ok := DifficultyDB("HARD"); !ok || difficulty != DifficultyHard {
		t.Fatal("difficulty mapping broken")
	}
	if status, ok := UserStatusDB("DISABLED"); !ok || status != UserDisabled {
		t.Fatal("user status mapping broken")
	}
	if UserRoleName(RoleAdmin) != "ADMIN" || UserRoleName(RoleUser) != "USER" {
		t.Fatal("role mapping broken")
	}
}
