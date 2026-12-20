package job

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	jobv1 "vogo/api/api/job/v1"
)

func TestParseBearerTokenRejectsMissingAndMalformedHeaders(t *testing.T) {
	for _, header := range []string{"", "Basic credentials", "Bearer", "Bearer first second", "bearer ", "Token secret"} {
		if got := parseBearerToken(header); got != "" {
			t.Fatalf("parseBearerToken(%q) = %q, want empty", header, got)
		}
	}
	if got := parseBearerToken("  bEaReR   trigger-redacted "); got != "trigger-redacted" {
		t.Fatalf("case-insensitive bearer parsing = %q", got)
	}
	if _, err := requiredBearerToken(nil); err == nil {
		t.Fatal("missing Authorization header must fail before service authentication")
	}
}

func TestTriggerExecutionIDUsesJSONStringEncoding(t *testing.T) {
	encoded, err := json.Marshal(jobv1.TriggerRes{ExecutionId: math.MaxInt64, Accepted: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"executionId":"9223372036854775807"`) {
		t.Fatalf("TriggerRes must encode ID as a string: %s", encoded)
	}
}
