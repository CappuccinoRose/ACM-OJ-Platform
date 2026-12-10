package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeSource struct {
	results  [][]TestCase
	errors   []error
	calls    int
	versions []int64
}

func (s *fakeSource) Fetch(_ context.Context, _ int64, version int64) ([]TestCase, error) {
	s.calls++
	s.versions = append(s.versions, version)
	index := s.calls - 1
	if index >= len(s.results) {
		index = len(s.results) - 1
	}
	if index < len(s.errors) && s.errors[index] != nil {
		return nil, s.errors[index]
	}
	return s.results[index], nil
}

func validCases(count int) []TestCase {
	result := make([]TestCase, 0, count)
	for index := 1; index <= count; index++ {
		result = append(result, TestCase{
			CaseNo: int64(index),
			Input:  "in",
			Output: "out",
		})
	}
	return result
}

func TestReaderUsesReplicaWhenComplete(t *testing.T) {
	replica := &fakeSource{results: [][]TestCase{validCases(2)}}
	primary := &fakeSource{results: [][]TestCase{validCases(2)}}
	reader := &Reader{Replica: replica, Primary: primary, RetryDelay: time.Millisecond}
	cases, err := reader.Load(context.Background(), 1001, 7, 2)
	if err != nil || len(cases) != 2 {
		t.Fatalf("unexpected result: %v %v", cases, err)
	}
	if replica.calls != 1 || primary.calls != 0 {
		t.Fatalf("unexpected calls replica=%d primary=%d", replica.calls, primary.calls)
	}
}

func TestReaderRetriesReplicaLagOnce(t *testing.T) {
	replica := &fakeSource{results: [][]TestCase{{}, validCases(2)}}
	primary := &fakeSource{results: [][]TestCase{validCases(2)}}
	reader := &Reader{Replica: replica, Primary: primary, RetryDelay: 5 * time.Millisecond}
	cases, err := reader.Load(context.Background(), 1001, 7, 2)
	if err != nil || len(cases) != 2 {
		t.Fatalf("unexpected result: %v %v", cases, err)
	}
	if replica.calls != 2 || primary.calls != 0 {
		t.Fatalf("unexpected calls replica=%d primary=%d", replica.calls, primary.calls)
	}
}

func TestReaderFallsBackToPrimaryOnlyAfterRetry(t *testing.T) {
	replica := &fakeSource{results: [][]TestCase{{}, {}}}
	primary := &fakeSource{results: [][]TestCase{validCases(2)}}
	reader := &Reader{Replica: replica, Primary: primary, RetryDelay: time.Millisecond}
	cases, err := reader.Load(context.Background(), 1001, 7, 2)
	if err != nil || len(cases) != 2 {
		t.Fatalf("unexpected result: %v %v", cases, err)
	}
	if replica.calls != 2 || primary.calls != 1 {
		t.Fatalf("unexpected calls replica=%d primary=%d", replica.calls, primary.calls)
	}
	if primary.versions[0] != 7 {
		t.Fatalf("primary must be queried by snapshot version, got %d", primary.versions[0])
	}
}

func TestReaderNeverDowngradesToLatestVersion(t *testing.T) {
	replica := &fakeSource{results: [][]TestCase{{}, {}}}
	primary := &fakeSource{results: [][]TestCase{{}}}
	reader := &Reader{Replica: replica, Primary: primary, RetryDelay: time.Millisecond}
	_, err := reader.Load(context.Background(), 1001, 7, 2)
	if !errors.Is(err, ErrCasesUnavailable) {
		t.Fatalf("expected ErrCasesUnavailable, got %v", err)
	}
	for _, version := range append(replica.versions, primary.versions...) {
		if version != 7 {
			t.Fatalf("engine must never query another version, got %d", version)
		}
	}
}

func TestReaderRejectsSequenceGap(t *testing.T) {
	cases := validCases(2)
	cases[1].CaseNo = 3
	replica := &fakeSource{results: [][]TestCase{cases, cases}}
	primary := &fakeSource{results: [][]TestCase{cases}}
	reader := &Reader{Replica: replica, Primary: primary, RetryDelay: time.Millisecond}
	if _, err := reader.Load(context.Background(), 1001, 7, 2); !errors.Is(err, ErrCasesUnavailable) {
		t.Fatalf("expected sequence gap rejection, got %v", err)
	}
}

func TestSelectQueryAlwaysFiltersByVersion(t *testing.T) {
	normalized := strings.Join(strings.Fields(selectCasesSQL), " ")
	if !strings.Contains(normalized, "WHERE problem_id = ? AND case_version = ?") {
		t.Fatalf("query must filter by problem and version: %s", normalized)
	}
}

func TestVerifyGrantsAcceptsReadOnlyAccount(t *testing.T) {
	grants := []string{
		"GRANT USAGE ON *.* TO `oj_engine_ro`@`%`",
		"GRANT SELECT ON `oj_judge`.`test_case` TO `oj_engine_ro`@`%`",
	}
	if err := VerifyGrants(grants); err != nil {
		t.Fatalf("expected read-only account to pass: %v", err)
	}
}

func TestVerifyGrantsRejectsWriteAndBusinessSchema(t *testing.T) {
	cases := [][]string{
		{"GRANT SELECT, INSERT ON `oj_judge`.`test_case` TO `x`@`%`"},
		{"GRANT UPDATE ON `oj_judge`.* TO `x`@`%`"},
		{"GRANT SELECT ON `oj`.`submit_record` TO `x`@`%`"},
		{"GRANT ALL PRIVILEGES ON *.* TO `x`@`%`"},
		{"GRANT SELECT ON `oj_judge`.`other` TO `x`@`%`"},
	}
	for _, grants := range cases {
		if err := VerifyGrants(grants); err == nil {
			t.Errorf("expected grants to be rejected: %v", grants)
		}
	}
}
