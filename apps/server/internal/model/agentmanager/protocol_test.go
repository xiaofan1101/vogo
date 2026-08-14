package agentmanager

import "testing"

func TestProtocolStartsAtV1(t *testing.T) {
	if ProtocolVersion != "1" {
		t.Fatalf("Agent protocol version=%q, want 1", ProtocolVersion)
	}
}
