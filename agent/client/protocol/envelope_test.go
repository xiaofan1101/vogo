package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEnvelopeV1WireContract(t *testing.T) {
	raw, err := json.Marshal(Envelope{
		ID:      "request-1",
		Type:    "heartbeat.result",
		Payload: json.RawMessage(`{"accepted":true}`),
		Error:   &Error{Code: 30001, Message: "lease expired", Retryable: false},
	})
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"id":"request-1","type":"heartbeat.result","payload":{"accepted":true},"error":{"code":30001,"message":"lease expired","retryable":false}}`
	if string(raw) != want {
		t.Fatalf("unexpected v1 envelope: got=%s want=%s", raw, want)
	}
	if Version != "1" {
		t.Fatalf("unexpected protocol version %q", Version)
	}
}

func TestChannelContractIsPurposeSpecific(t *testing.T) {
	want := []Channel{ChannelControl, ChannelTask, ChannelReport, ChannelLog, ChannelConfig, ChannelDiagnostic}
	if len(Channels) != len(want) {
		t.Fatalf("unexpected channels: %v", Channels)
	}
	for index := range want {
		if Channels[index] != want[index] {
			t.Fatalf("channel %d: got=%q want=%q", index, Channels[index], want[index])
		}
	}
}

func TestRemoteErrorClassificationUsesRetryableFlag(t *testing.T) {
	temporary := &Error{Code: 50, Message: "try again", Retryable: true}
	if temporary.Permanent() {
		t.Fatal("retryable remote error must not be permanent")
	}
	permanent := &Error{Code: 51, Message: "invalid", Retryable: false}
	if !permanent.Permanent() {
		t.Fatal("non-retryable remote error must be permanent")
	}
}

func TestAgentIDMatchesServerHeaderContract(t *testing.T) {
	for _, valid := range []string{"a", "Agent-01._:zone", strings.Repeat("a", 128)} {
		if err := ValidateAgentID(valid); err != nil {
			t.Fatalf("valid Agent ID %q rejected: %v", valid, err)
		}
	}
	for _, invalid := range []string{"", "任务Agent", "agent one", strings.Repeat("a", 129)} {
		if err := ValidateAgentID(invalid); err == nil {
			t.Fatalf("invalid Agent ID %q accepted", invalid)
		}
	}
}
