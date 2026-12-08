package diagnostics

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

func requireRedis(t *testing.T) context.Context {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires the Redis integration service")
	}
	return context.Background()
}

func testRequest(tenantID string, targetType TargetType, targetID string, deadline time.Time) Request {
	return Request{
		TenantID: tenantID, TargetType: targetType, TargetID: targetID, ID: strconv.FormatInt(snowflake.GenID(), 10),
		ProfileTypes: []ProfileType{ProfileCPU, ProfileHeap}, Seconds: 30, Deadline: deadline,
	}
}

func pendingIDs(t *testing.T, ctx context.Context, targetType TargetType) map[string]bool {
	t.Helper()
	requests, err := Pending(ctx, targetType, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, request := range requests {
		ids[request.ID] = true
	}
	return ids
}

func TestQueueHandsEachRequestToExactlyOneClaimer(t *testing.T) {
	ctx := requireRedis(t)
	request := testRequest("acme", TargetServer, "3", time.Now().Add(time.Minute))
	if err := Enqueue(ctx, request); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Withdraw(ctx, request) })
	if !pendingIDs(t, ctx, TargetServer)[request.ID] {
		t.Fatal("an enqueued request must be pending for its target type")
	}
	if pendingIDs(t, ctx, TargetAgent)[request.ID] {
		t.Fatal("a server request must not be offered to agents")
	}
	first, err := Claim(ctx, request)
	if err != nil || !first {
		t.Fatalf("first claim = %v, %v; want claimed", first, err)
	}
	second, err := Claim(ctx, request)
	if err != nil || second {
		t.Fatalf("second claim = %v, %v; want already claimed", second, err)
	}
	if pendingIDs(t, ctx, TargetServer)[request.ID] {
		t.Fatal("a claimed request must no longer be pending")
	}
}

func TestQueueDropsExpiredAndMalformedRequests(t *testing.T) {
	ctx := requireRedis(t)
	expired := testRequest("acme", TargetServer, "3", time.Now().Add(-time.Second))
	if err := Enqueue(ctx, expired); err != nil {
		t.Fatal(err)
	}
	malformed := "server|acme|3|" + strconv.FormatInt(snowflake.GenID(), 10)
	if _, err := g.Redis().Do(ctx, "HSET", requestsKey, malformed, `{"profileTypes":["bogus"]}`); err != nil {
		t.Fatal(err)
	}
	if pendingIDs(t, ctx, TargetServer)[expired.ID] {
		t.Fatal("an expired request must not be pending")
	}
	for _, field := range []string{expired.field(), malformed} {
		exists, err := g.Redis().Do(ctx, "HEXISTS", requestsKey, field)
		if err != nil || exists.Int() != 0 {
			t.Fatalf("field %s exists = %v, %v; want removed", field, exists, err)
		}
	}
}

func TestPendingForAgentOnlyReturnsRequestsForThatAgentAndTenant(t *testing.T) {
	ctx := requireRedis(t)
	deadline := time.Now().Add(time.Minute)
	mine := testRequest("acme", TargetAgent, "77", deadline)
	otherAgent := testRequest("acme", TargetAgent, "78", deadline)
	otherTenant := testRequest("globex", TargetAgent, "77", deadline)
	for _, request := range []Request{mine, otherAgent, otherTenant} {
		if err := Enqueue(ctx, request); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = Withdraw(ctx, request) })
	}
	// 缓存最多 2 秒：让本次读取一定刷新。
	pendingCache.mu.Lock()
	pendingCache.loadedAt = time.Time{}
	pendingCache.mu.Unlock()

	requests, err := PendingForAgent(ctx, "acme", "77", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0].ID != mine.ID || requests[0].Seconds != 30 || len(requests[0].ProfileTypes) != 2 {
		t.Fatalf("requests = %+v, want only the request for acme agent 77", requests)
	}
	if _, err := Claim(ctx, mine); err != nil {
		t.Fatal(err)
	}
	if requests, _ = PendingForAgent(ctx, "acme", "77", time.Now()); len(requests) != 0 {
		t.Fatalf("a claimed request must leave the gateway cache at once, got %+v", requests)
	}
}
