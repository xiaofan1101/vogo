package protocol

import (
	"encoding/json"
	"strings"
	"testing"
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
	if Version != "2" {
		t.Fatalf("log chunk negotiation requires Agent protocol v2, got %q", Version)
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
