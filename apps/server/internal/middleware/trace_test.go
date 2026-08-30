package middleware

import (
	"regexp"
	"strings"
	"testing"
)

func TestNormalizeOrGenerateTraceIDAcceptsOnlyBoundedSafeValues(t *testing.T) {
	const supplied = "req-2026_08.30:abc"
	if got := normalizeOrGenerateTraceID(supplied); got != supplied {
		t.Fatalf("valid request id changed: %q", got)
	}

	validGenerated := regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
	for _, unsafe := range []string{"bad\r\nX-Fake: injected", strings.Repeat("a", 129), "has whitespace", ""} {
		got := normalizeOrGenerateTraceID(unsafe)
		if got == unsafe || !validGenerated.MatchString(got) {
			t.Fatalf("unsafe request id %q produced %q", unsafe, got)
		}
	}
}
