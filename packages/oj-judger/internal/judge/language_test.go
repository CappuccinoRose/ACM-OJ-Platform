package judge

import (
	"strings"
	"testing"
	"time"
)

func TestLanguageCatalogMatchesDesign(t *testing.T) {
	for _, name := range []string{"c", "cpp", "java", "python", "go"} {
		language, ok := LookupLanguage(name)
		if !ok {
			t.Fatalf("missing language %s", name)
		}
		if language.SourceFile == "" || language.Compile == "" || language.RunTemplate == "" {
			t.Fatalf("incomplete language definition %s", name)
		}
	}
	if _, ok := LookupLanguage("rust"); ok {
		t.Fatal("rust must not be supported")
	}
}

func TestLanguageTimeMultipliers(t *testing.T) {
	cases := map[string]time.Duration{
		"c":      1000 * time.Millisecond,
		"cpp":    1000 * time.Millisecond,
		"go":     1000 * time.Millisecond,
		"java":   2000 * time.Millisecond,
		"python": 3000 * time.Millisecond,
	}
	for name, expected := range cases {
		language, _ := LookupLanguage(name)
		if got := language.CaseTimeout(1000); got != expected {
			t.Errorf("%s timeout=%v want %v", name, got, expected)
		}
	}
}

func TestRunScriptRedirectsReadOnlyInput(t *testing.T) {
	java, _ := LookupLanguage("java")
	script := java.RunScript(256, 3)
	if !strings.Contains(script, "-Xmx256m") {
		t.Errorf("java memory flag missing: %s", script)
	}
	if !strings.Contains(script, "< /workspace/input-3.txt") {
		t.Errorf("input redirect missing: %s", script)
	}
	python, _ := LookupLanguage("python")
	if !strings.Contains(python.Compile, "py_compile") {
		t.Errorf("python compile command mismatch: %s", python.Compile)
	}
	goLang, _ := LookupLanguage("go")
	if !strings.Contains(goLang.Compile, "go build") {
		t.Errorf("go compile command mismatch: %s", goLang.Compile)
	}
}
