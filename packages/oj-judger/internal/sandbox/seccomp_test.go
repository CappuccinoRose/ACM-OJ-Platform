package sandbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type seccompProfile struct {
	DefaultAction string `json:"defaultAction"`
	Syscalls      []struct {
		Names  []string `json:"names"`
		Action string   `json:"action"`
	} `json:"syscalls"`
}

func TestSeccompProfileIsDefaultDeny(t *testing.T) {
	raw, err := os.ReadFile("seccomp/oj-judge.json")
	if err != nil {
		t.Fatal(err)
	}
	var profile seccompProfile
	if err := json.Unmarshal(raw, &profile); err != nil {
		t.Fatalf("invalid seccomp json: %v", err)
	}
	if profile.DefaultAction != "SCMP_ACT_ERRNO" {
		t.Fatalf("seccomp must default deny, got %q", profile.DefaultAction)
	}

	allowed := map[string]bool{}
	denied := map[string]bool{}
	for _, item := range profile.Syscalls {
		target := allowed
		if item.Action == "SCMP_ACT_ERRNO" {
			target = denied
		}
		for _, name := range item.Names {
			target[name] = true
		}
	}
	for _, name := range []string{
		"read", "write", "execve", "clone", "clone3", "futex", "mmap", "pipe2", "socketpair",
	} {
		if !allowed[name] {
			t.Errorf("expected %s to be allowed for toolchains", name)
		}
	}
	for _, name := range []string{
		"socket", "connect", "bind", "listen", "mount", "umount2", "pivot_root", "ptrace",
		"unshare", "setns", "bpf", "keyctl", "add_key", "open_by_handle_at", "io_uring_setup",
		"userfaultfd", "perf_event_open", "process_vm_readv", "kcmp",
	} {
		if allowed[name] {
			t.Errorf("dangerous syscall %s must not be allowed", name)
		}
		if !denied[name] {
			t.Errorf("dangerous syscall %s must be explicitly denied", name)
		}
	}
	if allowed["socket"] || allowed["connect"] {
		t.Fatal("network syscalls must be blocked even if network namespace is misconfigured")
	}
	if err := ValidateSeccompProfile("seccomp/oj-judge.json"); err != nil {
		t.Fatalf("shipped profile must validate: %v", err)
	}
}

func TestValidateSeccompProfileRejectsAllowDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte(`{"defaultAction":"SCMP_ACT_ALLOW"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSeccompProfile(path); err == nil {
		t.Fatal("default allow profile must be rejected")
	}
}
