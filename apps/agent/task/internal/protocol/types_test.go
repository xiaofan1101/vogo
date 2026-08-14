package protocol

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestTaskSpecKeepsIdentifiersAndLeaseTokenAsJSONStrings(t *testing.T) {
	raw, err := json.Marshal(TaskSpec{
		ExecutionID: "9007199254740993", JobID: "9007199254740995", ShardID: "9007199254740997",
		AttemptID: "9007199254740999", LeaseToken: "42", HandlerName: "command",
	})
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, value := range []string{"9007199254740993", "9007199254740995", "9007199254740997", "9007199254740999", `"leaseToken":"42"`} {
		if !strings.Contains(text, value) {
			t.Fatalf("serialized task lost string value %q: %s", value, text)
		}
	}
	if strings.Contains(text, `"fence"`) {
		t.Fatalf("lease token must be the only fencing token: %s", text)
	}
}

func TestAgentCommandsIncludeExplicitResume(t *testing.T) {
	if CommandDrain != "drain" || CommandResume != "resume" {
		t.Fatalf("unexpected drain command contract: drain=%q resume=%q", CommandDrain, CommandResume)
	}
}

func TestRegisterResponseUsesExactLeaseTTLJSONName(t *testing.T) {
	if Version != "4" {
		t.Fatalf("runtime-environment WebSocket transport requires Agent protocol v4, got %q", Version)
	}
	raw, err := json.Marshal(RegisterResponse{
		Accepted: true, LeaseTTLSeconds: 30, MaxLogChunkBytes: MaxLogChunkBytes,
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"accepted":true,"leaseTTLSeconds":30,"maxLogChunkBytes":65536}` {
		t.Fatalf("Agent register JSON contract drifted: %s", raw)
	}
}

func TestRenewResponseAllowsEmptyExpiryOnlyForRejectedItem(t *testing.T) {
	const raw = `{"items":[` +
		`{"attemptId":"rejected","accepted":false,"leaseExpiresAt":"","reason":"stale lease"},` +
		`{"attemptId":"accepted","accepted":true,"leaseExpiresAt":"2026-08-13T12:34:56.123456789Z"}` +
		`]}`
	var response RenewResponse
	if err := json.Unmarshal([]byte(raw), &response); err != nil {
		t.Fatalf("rejected renewal with an empty expiry must not fail the batch: %v", err)
	}
	if len(response.Items) != 2 || response.Items[0].LeaseExpiresAt != nil {
		t.Fatalf("unexpected rejected renewal result: %#v", response.Items)
	}
	want, err := time.Parse(time.RFC3339Nano, "2026-08-13T12:34:56.123456789Z")
	if err != nil {
		t.Fatal(err)
	}
	if response.Items[1].LeaseExpiresAt == nil || !response.Items[1].LeaseExpiresAt.Equal(want) {
		t.Fatalf("accepted renewal expiry = %s, want %s", response.Items[1].LeaseExpiresAt, want)
	}

	for _, invalid := range []string{
		`{"items":[{"attemptId":"accepted","accepted":true}]}`,
		`{"items":[{"attemptId":"accepted","accepted":true,"leaseExpiresAt":null}]}`,
		`{"items":[{"attemptId":"accepted","accepted":true,"leaseExpiresAt":""}]}`,
		`{"items":[{"attemptId":"accepted","accepted":true,"leaseExpiresAt":"not-a-time"}]}`,
		`{"items":[{"attemptId":"accepted","accepted":true,"leaseExpiresAt":"0001-01-01T00:00:00Z"}]}`,
	} {
		if err = json.Unmarshal([]byte(invalid), &response); err == nil {
			t.Fatalf("accepted renewal must require a valid RFC3339Nano expiry: %s", invalid)
		}
	}
}
