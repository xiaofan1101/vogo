package jobcenter

import (
	"math"
	"strings"
	"testing"

	jobmodel "vogo/internal/model/jobcenter"
)

func TestValidateAgentRegisterInputBounds(t *testing.T) {
	valid := jobmodel.AgentRegisterInput{
		Hostname: "agent.example", Version: "1.0.0", Os: "linux", Arch: "amd64",
		Labels: map[string]string{"region": "ap-southeast-1"}, Capabilities: []string{"HTTP", "http", "shell"}, TotalSlots: 1,
	}
	capabilities, err := validateAgentRegisterPayload(valid)
	if err != nil || strings.Join(capabilities, ",") != "http,shell" {
		t.Fatalf("valid registration rejected or not normalized: capabilities=%v err=%v", capabilities, err)
	}

	tooManyLabels := make(map[string]string, maxAgentLabels+1)
	for index := 0; index <= maxAgentLabels; index++ {
		tooManyLabels[string(rune('a'+index%26))+strings.Repeat("x", index/26)] = "value"
	}
	tooManyCapabilities := make([]string, maxAgentCapabilities+1)
	for index := range tooManyCapabilities {
		tooManyCapabilities[index] = "http"
	}
	for _, input := range []jobmodel.AgentRegisterInput{
		{Hostname: "h", Version: "1", TotalSlots: maxAgentSlots + 1, Capabilities: []string{"http"}},
		{Hostname: strings.Repeat("h", 256), Version: "1", TotalSlots: 1, Capabilities: []string{"http"}},
		{Hostname: "h", Version: strings.Repeat("v", 33), TotalSlots: 1, Capabilities: []string{"http"}},
		{Hostname: "h", Version: "1", Os: strings.Repeat("o", 33), TotalSlots: 1, Capabilities: []string{"http"}},
		{Hostname: "h", Version: "1", Arch: strings.Repeat("a", 33), TotalSlots: 1, Capabilities: []string{"http"}},
		{Hostname: "h", Version: "1", Labels: tooManyLabels, TotalSlots: 1, Capabilities: []string{"http"}},
		{Hostname: "h", Version: "1", Labels: map[string]string{strings.Repeat("k", 129): "v"}, TotalSlots: 1, Capabilities: []string{"http"}},
		{Hostname: "h", Version: "1", Labels: map[string]string{"key": strings.Repeat("v", 513)}, TotalSlots: 1, Capabilities: []string{"http"}},
		{Hostname: "h", Version: "1", TotalSlots: 1, Capabilities: tooManyCapabilities},
		{Hostname: "h", Version: "1", TotalSlots: 1, Capabilities: []string{"unknown"}},
	} {
		if _, err = validateAgentRegisterPayload(input); err == nil {
			t.Fatalf("oversized or unsupported registration payload accepted: %#v", input)
		}
	}
}

func TestEffectiveAgentLogChunkBytesHonorsRuntimeAndProtocolLimits(t *testing.T) {
	if got := effectiveAgentLogChunkBytes(4096); got != 4096 {
		t.Fatalf("runtime log chunk limit = %d, want 4096", got)
	}
	if got := effectiveAgentLogChunkBytes(1024 * 1024); got != maxPublicAgentLogChunkBytes {
		t.Fatalf("protocol log chunk limit = %d, want %d", got, maxPublicAgentLogChunkBytes)
	}
}

func TestValidateAgentHeartbeatAndPollPayloadBounds(t *testing.T) {
	running := jobmodel.AgentRunningAttempt{
		ExecutionId: 1, JobId: 2, AttemptId: 3, LeaseToken: 4,
		StartedAt: "2026-08-13T00:00:00Z", HandlerName: "http",
	}
	if err := validateAgentHeartbeatPayload(jobmodel.AgentHeartbeatInput{TotalSlots: 1, AvailableSlots: 0, Running: []jobmodel.AgentRunningAttempt{running}}); err != nil {
		t.Fatalf("valid heartbeat rejected: %v", err)
	}
	if err := validateAgentHeartbeatPayload(jobmodel.AgentHeartbeatInput{TotalSlots: maxAgentSlots + 1, AvailableSlots: 1}); err == nil {
		t.Fatal("heartbeat slots above the batch protocol limit accepted")
	}
	tooMany := make([]jobmodel.AgentRunningAttempt, maxAgentRunningAttempts+1)
	if err := validateAgentHeartbeatPayload(jobmodel.AgentHeartbeatInput{TotalSlots: 1, Running: tooMany}); err == nil {
		t.Fatal("oversized running attempt list accepted")
	}
	running.HandlerName = strings.Repeat("h", 129)
	if err := validateAgentHeartbeatPayload(jobmodel.AgentHeartbeatInput{TotalSlots: 1, Running: []jobmodel.AgentRunningAttempt{running}}); err == nil {
		t.Fatal("oversized running attempt field accepted")
	}
	if _, err := validateAgentPollCapabilities(make([]string, maxAgentCapabilities+1)); err == nil {
		t.Fatal("oversized poll capability list accepted")
	}
	if _, err := validateAgentPollCapabilities([]string{"unknown"}); err == nil {
		t.Fatal("unsupported poll capability accepted")
	}
}

func TestValidateAgentPollSlotBounds(t *testing.T) {
	if err := validateAgentPollSlots(maxAgentSlots); err != nil {
		t.Fatalf("maximum Agent poll slots rejected: %v", err)
	}
	if err := validateAgentPollSlots(maxAgentSlots + 1); err == nil {
		t.Fatal("Agent poll slots above the protocol limit accepted")
	}
}

func TestPollAssignmentLimitProtectsWebSocketResponseBudget(t *testing.T) {
	for _, testCase := range []struct {
		available int
		want      int
	}{
		{available: 1000, want: maxPollAssignmentsPerResponse},
		{available: 8, want: 8},
		{available: 3, want: 3},
		{available: 0, want: 0},
	} {
		if got := pollAssignmentLimit(testCase.available); got != testCase.want {
			t.Fatalf("pollAssignmentLimit(%d)=%d want %d", testCase.available, got, testCase.want)
		}
	}
}

func TestValidateAgentRenewPayloadBounds(t *testing.T) {
	valid := []jobmodel.AgentLeaseRef{{AttemptId: 1, LeaseToken: 2}}
	if err := validateAgentRenewItems(valid); err != nil {
		t.Fatalf("valid lease renewal rejected: %v", err)
	}
	if err := validateAgentRenewItems(nil); err == nil {
		t.Fatal("empty lease renewal accepted")
	}
	if err := validateAgentRenewItems(make([]jobmodel.AgentLeaseRef, maxAgentLeaseRenewals+1)); err == nil {
		t.Fatal("oversized lease renewal accepted")
	}
	if err := validateAgentRenewItems([]jobmodel.AgentLeaseRef{{AttemptId: 0, LeaseToken: 2}}); err == nil {
		t.Fatal("invalid lease renewal identity accepted")
	}
}

func TestValidateAgentCredentialInputBounds(t *testing.T) {
	valid := jobmodel.AgentCredentialInput{GroupId: 1, AgentId: "agent-1", Name: "Agent 1"}
	if err := validateAgentCredentialInput(valid); err != nil {
		t.Fatalf("valid Agent credential input rejected: %v", err)
	}
	for _, input := range []jobmodel.AgentCredentialInput{
		{GroupId: 0, AgentId: "agent-1"},
		{GroupId: 1},
		{GroupId: 1, AgentId: strings.Repeat("a", 129)},
		{GroupId: 1, AgentId: "Agent 中文"},
		{GroupId: 1, AgentId: "agent with space"},
		{GroupId: 1, AgentId: "-leading-dash"},
		{GroupId: 1, AgentId: "agent-1", Name: strings.Repeat("n", 129)},
	} {
		if err := validateAgentCredentialInput(input); err == nil {
			t.Fatalf("invalid Agent credential input accepted: %#v", input)
		}
	}
	if err := validateAgentCredentialInput(jobmodel.AgentCredentialInput{Id: 1}); err != nil {
		t.Fatalf("credential rotation does not require creation fields: %v", err)
	}
}

func TestValidateAgentCommandAndLogBounds(t *testing.T) {
	if err := validateAgentCommandAckPayload(jobmodel.AgentCommandAckInput{CommandId: "drain:1", Status: "completed", Message: strings.Repeat("x", 1025)}); err == nil {
		t.Fatal("oversized Agent command message accepted")
	}
	chunk := jobmodel.AgentLogChunk{
		ExecutionId: 1, JobId: 2, AttemptId: 3, LeaseToken: 4,
		Seq: math.MaxInt64, Stream: "stdout", Content: "log", CreatedAt: "2026-08-13T00:00:00Z",
	}
	if err := validateAgentLogChunks([]jobmodel.AgentLogChunk{chunk}, 1024); err != nil {
		t.Fatalf("maximum safe Agent log sequence rejected: %v", err)
	}
	for _, seq := range []uint64{0, math.MaxInt64 + 1} {
		chunk.Seq = seq
		if err := validateAgentLogChunks([]jobmodel.AgentLogChunk{chunk}, 1024); err == nil {
			t.Fatalf("unsafe Agent log sequence accepted: %d", seq)
		}
	}
	chunk.Seq = 1
	chunk.Content = "log\x00entry"
	if err := validateAgentLogChunks([]jobmodel.AgentLogChunk{chunk}, 1024); err == nil {
		t.Fatal("PostgreSQL-incompatible NUL log content accepted")
	}
	chunk.Content = strings.Repeat("x", maxPublicAgentLogChunkBytes+1)
	if err := validateAgentLogChunks([]jobmodel.AgentLogChunk{chunk}, effectiveAgentLogChunkBytes(1024*1024)); err == nil {
		t.Fatal("log chunk above the advertised public protocol limit accepted")
	}
}

func TestValidateAgentCompletionRejectsPostgreSQLIncompatibleText(t *testing.T) {
	for _, values := range [][2]string{{"output\x00value", ""}, {"", "error\x00value"}} {
		if err := validateAgentCompletionPayload(values[0], values[1]); err == nil {
			t.Fatalf("PostgreSQL-incompatible completion accepted: output=%q error=%q", values[0], values[1])
		}
	}
}
