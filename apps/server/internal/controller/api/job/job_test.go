package job

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	v1 "vogo/api/api/job/v1"
	"vogo/internal/consts"
	jobmodel "vogo/internal/model/jobcenter"
)

func TestParseBearerTokenRejectsMissingAndMalformedHeaders(t *testing.T) {
	for _, header := range []string{
		"",
		"Basic credentials",
		"Bearer",
		"Bearer first second",
		"bearer ",
		"Token vja_secret",
	} {
		if got := parseBearerToken(header); got != "" {
			t.Fatalf("parseBearerToken(%q) = %q, want empty", header, got)
		}
	}
	if got := parseBearerToken("  bEaReR   vja_redacted "); got != "vja_redacted" {
		t.Fatalf("case-insensitive bearer parsing = %q", got)
	}
	if _, err := requiredBearerToken(nil); err == nil {
		t.Fatal("missing Authorization header must fail before service authentication")
	}
}

func TestValidateAgentProtocolVersionRejectsMissingAndMismatchedClients(t *testing.T) {
	if err := validateAgentProtocolVersion(v1.AgentProtocolVersion); err != nil {
		t.Fatalf("current Agent protocol version rejected: %v", err)
	}
	for _, version := range []string{"", "0", "1", "3", " 2 "} {
		if err := validateAgentProtocolVersion(version); err == nil || !strings.Contains(err.Error(), "升级") {
			t.Fatalf("Agent protocol version %q must fail with upgrade guidance: %v", version, err)
		}
	}
}

func TestEveryAgentControllerEntryValidatesProtocolVersion(t *testing.T) {
	raw, err := os.ReadFile("job.go")
	if err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(string(raw), "requiredAgentRequest(ctx)"); count != 8 {
		t.Fatalf("all 8 Agent endpoints must validate protocol and bearer through one helper, got %d", count)
	}
}

func TestPublicControllerErrorsCarrySafeClientCodes(t *testing.T) {
	authErr := publicAuthError("Agent 凭证无效")
	if got := gerror.Code(authErr).Code(); got != consts.CodeInvalidToken {
		t.Fatalf("auth error code = %d, want %d", got, consts.CodeInvalidToken)
	}
	if authErr.Error() != "Agent 凭证无效" {
		t.Fatalf("auth error message changed: %q", authErr.Error())
	}

	inputErr := publicInputError("执行尝试 ID 无效")
	if got := gerror.Code(inputErr).Code(); got != consts.CodeParamInvalid {
		t.Fatalf("input error code = %d, want %d", got, consts.CodeParamInvalid)
	}
	if gerror.Code(gerror.New("raw service error")) != gcode.CodeNil {
		t.Fatal("test assumption: uncoded service errors must remain distinguishable at the response boundary")
	}
}

func TestPublicIdentifiersPreserveInt64PrecisionAndRejectInvalidValues(t *testing.T) {
	const maxID = "9223372036854775807"
	got, err := parsePositiveID(maxID, "ID")
	if err != nil || got != math.MaxInt64 {
		t.Fatalf("parsePositiveID(max) = (%d, %v)", got, err)
	}
	for _, value := range []string{"", "0", "-1", "1.5", "abc", "9223372036854775808"} {
		if _, err := parsePositiveID(value, "ID"); err == nil {
			t.Fatalf("parsePositiveID(%q) must fail", value)
		}
	}
	if got, err := parseOptionalID("", "ID"); err != nil || got != 0 {
		t.Fatalf("parseOptionalID(empty) = (%d, %v)", got, err)
	}
	if _, err := parseOptionalID("0", "ID"); err == nil {
		t.Fatal("parseOptionalID(0) must fail")
	}
}

func TestTriggerExecutionIDUsesJSONStringEncoding(t *testing.T) {
	encoded, err := json.Marshal(v1.TriggerRes{ExecutionId: math.MaxInt64, Accepted: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"executionId":"9223372036854775807"`) {
		t.Fatalf("TriggerRes must encode ID as a string: %s", encoded)
	}
}

func TestAgentDTOExplicitMappingPreservesProtocolFields(t *testing.T) {
	assignment, err := toAPIAssignment(jobmodel.AgentAssignment{
		ExecutionId: math.MaxInt64,
		JobId:       math.MaxInt64 - 1,
		ShardId:     0,
		AttemptId:   math.MaxInt64 - 2,
		AttemptNo:   3,
		LeaseToken:  math.MaxInt64 - 3,

		LeaseExpiresAt: "2026-08-13T00:00:00Z",
		HandlerName:    "http",
		Payload:        json.RawMessage(`{"url":"https://example.invalid/task","method":"POST"}`),
		TimeoutSeconds: 30,
		DeadlineAt:     "2026-08-13T00:00:30Z",
		IdempotencyKey: "job:attempt",
		ShardIndex:     1,
		ShardTotal:     4,
	})
	if err != nil {
		t.Fatal(err)
	}
	if assignment.ExecutionId != "9223372036854775807" || assignment.JobId != "9223372036854775806" || assignment.AttemptId != "9223372036854775805" || assignment.LeaseToken != "9223372036854775804" {
		t.Fatalf("agent assignment IDs lost precision: %#v", assignment)
	}
	if assignment.ShardId != "" || assignment.Payload["url"] != "https://example.invalid/task" || assignment.Payload["method"] != "POST" || assignment.HandlerName != "http" || assignment.ShardIndex != 1 || assignment.ShardTotal != 4 {
		t.Fatalf("agent assignment mapping is incomplete: %#v", assignment)
	}

	running, err := toModelRunningAttempts([]v1.AgentRunningAttempt{{
		ExecutionId: "9223372036854775807", JobId: "9223372036854775806", AttemptId: "9223372036854775805", LeaseToken: "9223372036854775804",
		StartedAt: "2026-08-13T00:00:00Z", LastLogSeq: 9, HandlerName: "http",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(running) != 1 || running[0].ExecutionId != math.MaxInt64 || running[0].LeaseToken != math.MaxInt64-3 || running[0].ShardId != 0 || running[0].LastLogSeq != 9 {
		t.Fatalf("Agent heartbeat DTO mapping is incomplete: %#v", running)
	}
}

func TestAgentDTORejectsInvalidIdentifierBeforeServiceCall(t *testing.T) {
	_, err := toModelLogChunk(v1.AgentLogChunk{ExecutionId: "invalid", JobId: "1", AttemptId: "2", LeaseToken: "3"})
	if err == nil {
		t.Fatal("invalid execution ID must be rejected")
	}
	for _, seq := range []int64{0, -1} {
		_, err = toModelLogChunk(v1.AgentLogChunk{ExecutionId: "1", JobId: "2", AttemptId: "3", LeaseToken: "4", Seq: seq})
		if err == nil {
			t.Fatalf("unsafe log sequence %d must be rejected before service call", seq)
		}
	}
	_, err = toModelAgentStart(&v1.AgentStartReq{ExecutionId: "1", JobId: "2", AttemptId: "3", LeaseToken: "0"})
	if err == nil {
		t.Fatal("zero lease token must be rejected")
	}
}

func TestControllerDoesNotSerializeCredentials(t *testing.T) {
	encoded, err := json.Marshal(v1.AgentPollRes{Assignments: []v1.AgentAssignment{{
		ExecutionId: "1", JobId: "2", AttemptId: "3", LeaseToken: "4", HandlerName: "http", Payload: map[string]any{},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"authorization", "bearer", "secretHash", "tokenId"} {
		if strings.Contains(strings.ToLower(string(encoded)), strings.ToLower(forbidden)) {
			t.Fatalf("Agent protocol response must not contain %q: %s", forbidden, encoded)
		}
	}
}
