package agentmanager

import (
	"context"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	agentmodel "vogo/internal/model/agentmanager"
)

func TestCertificateIdentityRequiresTenantAndTypeBoundSPIFFEURI(t *testing.T) {
	certificate := &x509.Certificate{URIs: []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/tenant/tenant-a/agent/task/agent-a"}}}
	if !certificateMatchesAgent(certificate, "tenant-a", agentmodel.AgentTypeTask, "agent-a") {
		t.Fatalf("valid tenant-and-type-bound certificate identity was rejected: %#v", certificate)
	}
	for _, certificate := range []*x509.Certificate{
		{Subject: pkix.Name{CommonName: "agent-a"}},
		{URIs: []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/agent/agent-a"}}},
		{Subject: pkix.Name{CommonName: "agent-a-prefix"}},
		{URIs: []*url.URL{{Scheme: "https", Host: "vogo", Path: "/agent/agent-a"}}},
		{URIs: []*url.URL{{Scheme: "spiffe", Host: "attacker", Path: "/agent/agent-a"}}},
		{URIs: []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/tenant/tenant-a/agent/agent-a"}}},
		{URIs: []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/tenant/other/agent/task/agent-a"}}},
		{URIs: []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/tenant/tenant-a/agent/other/agent-a"}}},
	} {
		if certificateMatchesAgent(certificate, "tenant-a", agentmodel.AgentTypeTask, "agent-a") {
			t.Fatalf("unbound certificate identity was accepted: %#v", certificate)
		}
	}
}

func TestChannelMessageAllowListKeepsPurposesIsolated(t *testing.T) {
	tests := []struct {
		channel     agentmodel.Channel
		messageType string
		allowed     bool
	}{
		{agentmodel.ChannelControl, agentmodel.MessageCommandAck, true},
		{agentmodel.ChannelControl, agentmodel.MessageLogs, false},
		{agentmodel.ChannelTask, agentmodel.MessagePoll, true},
		{agentmodel.ChannelTask, agentmodel.MessageHeartbeat, false},
		{agentmodel.ChannelReport, agentmodel.MessageRegister, true},
		{agentmodel.ChannelReport, agentmodel.MessageComplete, true},
		{agentmodel.ChannelReport, agentmodel.MessageLogs, false},
		{agentmodel.ChannelLog, agentmodel.MessageLogs, true},
		{agentmodel.ChannelLog, agentmodel.MessagePoll, false},
	}
	for _, test := range tests {
		if got := messageAllowed(test.channel, test.messageType); got != test.allowed {
			t.Fatalf("messageAllowed(%q, %q) = %t, want %t", test.channel, test.messageType, got, test.allowed)
		}
	}
}

func TestWireErrorSanitizesInternalFailures(t *testing.T) {
	internal := errors.New("pq: password=secret SELECT * FROM private_table")
	wire := safeWireError(internal)
	encoded, err := json.Marshal(wire)
	if err != nil {
		t.Fatal(err)
	}
	text := string(encoded)
	for _, secret := range []string{"password", "secret", "SELECT", "private_table"} {
		if strings.Contains(text, secret) {
			t.Fatalf("internal error leaked %q: %s", secret, text)
		}
	}
	if wire.Code != consts.CodeError || !wire.Retryable {
		t.Fatalf("internal failure must be generic and retryable: %#v", wire)
	}

	client := gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "Agent ID 无效")
	wire = safeWireError(client)
	if wire.Code != consts.CodeParamInvalid || wire.Message != "Agent ID 无效" || wire.Retryable {
		t.Fatalf("safe client error mapping changed: %#v", wire)
	}
}

func TestReauthenticationFailurePreservesRetryability(t *testing.T) {
	request := agentmodel.Envelope{ID: "request-a", Type: agentmodel.MessageLogs}
	internal := responseEnvelope(request, nil, errors.New("database temporarily unavailable"))
	if internal.Error == nil || !internal.Error.Retryable || internal.Error.Message != internalWireErrorMessage {
		t.Fatalf("transient reauthentication failure must remain retryable and sanitized: %#v", internal.Error)
	}
	invalidCredential := responseEnvelope(request, nil, publicAuthError("Agent 凭证已失效"))
	if invalidCredential.Error == nil || invalidCredential.Error.Retryable || invalidCredential.Error.Code != consts.CodeInvalidToken {
		t.Fatalf("invalid Agent credential must remain a permanent rejection: %#v", invalidCredential.Error)
	}
}

func TestTaskProviderSupportsPerMessageCredentialReauthentication(t *testing.T) {
	var provider Provider = NewTaskProvider(nil)
	if err := provider.Reauthenticate(context.Background(), agentmodel.Identity{}); err == nil {
		t.Fatal("task WebSocket connections must fail closed when cached credentials cannot be reauthenticated")
	}
}

func TestIdentityJSONNeverExposesCachedBearerToken(t *testing.T) {
	raw, err := json.Marshal(agentmodel.Identity{TenantId: "tenant-a", AgentId: "agent-a", BearerToken: "secret-token"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "secret-token") || strings.Contains(strings.ToLower(string(raw)), "bearer") {
		t.Fatalf("cached WebSocket credential leaked through Identity JSON: %s", raw)
	}
}

func TestEnvelopeValidationRejectsLogInjectionAndOversizedMetadata(t *testing.T) {
	for _, envelope := range []agentmodel.Envelope{
		{ID: "", Type: agentmodel.MessagePoll},
		{ID: "request\nforged", Type: agentmodel.MessagePoll},
		{ID: strings.Repeat("a", 129), Type: agentmodel.MessagePoll},
		{ID: "request-1", Type: "unknown"},
		{ID: "request-1", Type: agentmodel.MessagePoll, Error: &agentmodel.WireError{Code: 1}},
	} {
		if err := validateInboundEnvelope(envelope, agentmodel.ChannelTask); err == nil {
			t.Fatalf("unsafe envelope was accepted: %#v", envelope)
		}
	}
}
