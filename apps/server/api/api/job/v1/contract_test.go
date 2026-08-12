package v1

import (
	"context"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

func TestPublicJobAndAgentMetaPaths(t *testing.T) {
	tests := []struct {
		req  any
		path string
	}{
		{TriggerReq{}, "/job/v1/trigger"},
		{AgentRegisterReq{}, "/job/v1/agent/register"},
		{AgentHeartbeatReq{}, "/job/v1/agent/heartbeat"},
		{AgentPollReq{}, "/job/v1/agent/poll"},
		{AgentStartReq{}, "/job/v1/agent/start"},
		{AgentRenewReq{}, "/job/v1/agent/renew"},
		{AgentLogsReq{}, "/job/v1/agent/logs"},
		{AgentCompleteReq{}, "/job/v1/agent/complete"},
		{AgentCommandReq{}, "/job/v1/agent/command"},
	}
	for _, test := range tests {
		meta, ok := reflect.TypeOf(test.req).FieldByName("Meta")
		if !ok {
			t.Fatalf("%T is missing g.Meta", test.req)
		}
		got := string(meta.Tag)
		if !strings.Contains(got, `path:"`+test.path+`"`) || !strings.Contains(got, `method:"post"`) {
			t.Fatalf("%T meta = %s", test.req, got)
		}
	}
}

func TestAgentLeaseAndLogIDsAreJSONStrings(t *testing.T) {
	field, ok := reflect.TypeOf(TriggerRes{}).FieldByName("ExecutionId")
	if !ok || !strings.Contains(field.Tag.Get("json"), ",string") {
		t.Fatal("TriggerRes.ExecutionId must serialize as JSON string")
	}
	for _, target := range []any{AgentAssignment{}, AgentStartReq{}, AgentLeaseRef{}, AgentLogChunk{}, AgentCompleteReq{}} {
		if _, ok := reflect.TypeOf(target).FieldByName("LeaseToken"); !ok {
			t.Fatalf("%T must carry the opaque lease token", target)
		}
		if _, ok := reflect.TypeOf(target).FieldByName("Fence"); ok {
			t.Fatalf("%T must not expose a second fencing field", target)
		}
	}
	for _, target := range []any{AgentRenewReq{}, AgentLogsReq{}} {
		if _, ok := reflect.TypeOf(target).FieldByName("Items"); !ok {
			if _, ok = reflect.TypeOf(target).FieldByName("Chunks"); !ok {
				t.Fatalf("%T must use the Agent batch protocol", target)
			}
		}
	}
}

func TestAgentRegisterResponseUsesExactLeaseTTLJSONName(t *testing.T) {
	if AgentProtocolVersion != "2" {
		t.Fatalf("log chunk negotiation requires Agent protocol v2, got %q", AgentProtocolVersion)
	}
	raw, err := json.Marshal(AgentRegisterRes{Accepted: true, LeaseTTLSeconds: 30, MaxLogChunkBytes: 65536})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"accepted":true,"leaseTTLSeconds":30,"maxLogChunkBytes":65536}` {
		t.Fatalf("Agent register JSON contract drifted: %s", raw)
	}
}

func TestAgentLogChunkSequenceStartsAtOne(t *testing.T) {
	chunk := AgentLogChunk{
		ExecutionId: "1", JobId: "2", AttemptId: "3", LeaseToken: "4",
		Seq: 0, Stream: "stdout", Content: "log",
	}
	if err := g.Validator().Data(chunk).Run(context.Background()); err == nil {
		t.Fatal("zero log sequence must be rejected")
	}
	chunk.Seq = 1
	if err := g.Validator().Data(chunk).Run(context.Background()); err != nil {
		t.Fatalf("first log sequence must be accepted: %v", err)
	}
	chunk.Seq = math.MaxInt64
	if err := g.Validator().Data(chunk).Run(context.Background()); err != nil {
		t.Fatalf("maximum PostgreSQL bigint log sequence must be accepted: %v", err)
	}
	var oversized AgentLogChunk
	if err := json.Unmarshal([]byte(`{"seq":9223372036854775808}`), &oversized); err == nil {
		t.Fatal("log sequence beyond PostgreSQL bigint must fail JSON binding")
	}
}

func TestPublicAgentCollectionValidationUsesElementCounts(t *testing.T) {
	ctx := context.Background()
	const id = "1234567890123456789"
	tests := []struct {
		name string
		data any
	}{
		{
			name: "register capabilities and labels",
			data: AgentRegisterReq{
				AgentId: "agent-1", ExecutorGroup: "default", Hostname: "agent.example",
				Version: "1.0.0", Labels: map[string]string{"region": "ap-southeast-1"},
				Capabilities: []string{"http"}, TotalSlots: 1,
			},
		},
		{
			name: "heartbeat running attempts",
			data: AgentHeartbeatReq{
				AgentId: "agent-1", ExecutorGroup: "default", TotalSlots: 1,
				Running: []AgentRunningAttempt{{
					ExecutionId: id, JobId: id, AttemptId: id, LeaseToken: "4",
					StartedAt: "2026-08-13T04:48:06.769186+08:00", HandlerName: "http",
				}},
			},
		},
		{
			name: "poll capabilities",
			data: AgentPollReq{
				AgentId: "agent-1", ExecutorGroup: "default", AvailableSlots: 1,
				WaitSeconds: 30, Capabilities: []string{"http"},
			},
		},
		{
			name: "renew lease items",
			data: AgentRenewReq{
				AgentId: "agent-1",
				Items:   []AgentLeaseRef{{AttemptId: id, LeaseToken: "4"}},
			},
		},
		{
			name: "log chunks",
			data: AgentLogsReq{
				AgentId: "agent-1",
				Chunks: []AgentLogChunk{{
					ExecutionId: id, JobId: id, AttemptId: id, LeaseToken: "4",
					Seq: 1, Stream: "stdout", Content: `{"status":"ok"}`,
					CreatedAt: "2026-08-13T04:48:06.769186+08:00",
				}},
			},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if err := g.Validator().Data(testCase.data).Run(ctx); err != nil {
				t.Fatalf("valid one-element collection rejected: %v", err)
			}
		})
	}
}

func TestPublicAgentDTOsDeclareStringBounds(t *testing.T) {
	tests := []struct {
		target any
		field  string
		want   string
	}{
		{AgentRegisterReq{}, "Hostname", "length:1,255"},
		{AgentCommandReq{}, "Message", "length:0,1024"},
	}
	for _, testCase := range tests {
		field, ok := reflect.TypeOf(testCase.target).FieldByName(testCase.field)
		if !ok || !strings.Contains(field.Tag.Get("v"), testCase.want) {
			t.Fatalf("%T.%s must declare %q bound: %s", testCase.target, testCase.field, testCase.want, field.Tag.Get("v"))
		}
	}
}

func TestPublicAgentCollectionsDoNotUseStringLengthRules(t *testing.T) {
	for _, testCase := range []struct {
		target any
		field  string
	}{
		{AgentRegisterReq{}, "Labels"},
		{AgentRegisterReq{}, "Capabilities"},
		{AgentHeartbeatReq{}, "Running"},
		{AgentPollReq{}, "Capabilities"},
		{AgentRenewReq{}, "Items"},
		{AgentLogsReq{}, "Chunks"},
	} {
		field, ok := reflect.TypeOf(testCase.target).FieldByName(testCase.field)
		if !ok {
			t.Fatalf("%T.%s is missing", testCase.target, testCase.field)
		}
		if strings.Contains(field.Tag.Get("v"), "length:") {
			t.Fatalf("%T.%s must validate element counts in the service layer: %s", testCase.target, testCase.field, field.Tag.Get("v"))
		}
	}
}

func TestPublicAgentSlotBoundsMatchBatchProtocol(t *testing.T) {
	ctx := context.Background()
	for _, request := range []any{
		AgentRegisterReq{
			AgentId: "agent-1", ExecutorGroup: "default", Hostname: "agent.example",
			Version: "1.0.0", Capabilities: []string{"http"}, TotalSlots: 1001,
		},
		AgentHeartbeatReq{
			AgentId: "agent-1", ExecutorGroup: "default", TotalSlots: 1001, AvailableSlots: 1001,
		},
		AgentPollReq{
			AgentId: "agent-1", ExecutorGroup: "default", AvailableSlots: 1001,
			WaitSeconds: 30, Capabilities: []string{"http"},
		},
	} {
		if err := g.Validator().Data(request).Run(ctx); err == nil {
			t.Fatalf("%T must reject slots above the 1000-item heartbeat/renew limit", request)
		}
	}
}

func TestTriggerParamsDoNotUseStringLengthValidation(t *testing.T) {
	field, ok := reflect.TypeOf(TriggerReq{}).FieldByName("Params")
	if !ok || strings.Contains(field.Tag.Get("v"), "length:") {
		t.Fatalf("trigger parameter maps must use serialized-byte service validation: %s", field.Tag.Get("v"))
	}
	request := TriggerReq{RequestId: "request-1", Params: map[string]any{"payload": strings.Repeat("x", 2048)}}
	if err := g.Validator().Data(request).Run(context.Background()); err != nil {
		t.Fatalf("valid trigger params below the service byte limit rejected: %v", err)
	}
}
