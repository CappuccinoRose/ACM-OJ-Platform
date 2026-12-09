package httpx

import (
	"testing"
	"time"
)

func TestFormatTimeUsesShanghaiMillis(t *testing.T) {
	value := time.Date(2026, 12, 9, 2, 0, 0, 123456789, time.UTC)
	got := FormatTime(value)
	want := "2026-12-09T10:00:00.123+08:00"
	if got != want {
		t.Fatalf("FormatTime = %s, want %s", got, want)
	}
}

func TestFormatTimePtr(t *testing.T) {
	if FormatTimePtr(nil) != nil {
		t.Fatal("nil time should map to nil")
	}
	value := time.Date(2026, 12, 9, 10, 0, 0, 0, TimeLocation)
	formatted := FormatTimePtr(&value)
	if formatted == nil || *formatted != "2026-12-09T10:00:00.000+08:00" {
		t.Fatalf("unexpected formatted time: %v", formatted)
	}
}
