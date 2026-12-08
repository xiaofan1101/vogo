package configcenter

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	systemopenapi "vogo/internal/service/system/openapi"
)

func testClientIdentity(tenantID, key string, public bool) model.ConfigCenterClientIdentity {
	return model.ConfigCenterClientIdentity{TenantId: tenantID, ManagedAccess: &model.OpenAPIAccess{
		TenantId: tenantID, Key: key, Public: public, Code: systemopenapi.OpenAPIConfigSubscribe,
	}}
}

func idleReleaseScan(context.Context, string) (map[int64]int64, error) { return map[int64]int64{}, nil }

func passThroughRefresh(_ context.Context, access model.OpenAPIAccess, _ string) (model.OpenAPIAccess, error) {
	return access, nil
}

func isTooManyLongPolls(err error) bool {
	return err != nil && gerror.Code(err).Code() == consts.CodeParamInvalid && strings.Contains(err.Error(), "连接过多")
}

// clientLongPollCounts 读取登记表当前的名额占用：总数、有长轮询的租户数、有长轮询的凭据数。
func clientLongPollCounts(hub *clientLongPollHub) (total, tenants, credentials int) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	return hub.total, len(hub.tenants), len(hub.credentials)
}

func waitForCondition(timeout time.Duration, ready func() bool) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ready() {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return ready()
}

func TestClientLongPollHubRejectsBeyondEachLimitImmediately(t *testing.T) {
	hub := newClientLongPollHub(clientLongPollLimits{credential: 2, tenant: 3, process: 4}, time.Hour, time.Hour, idleReleaseScan, passThroughRefresh)
	acquire := func(tenantID, key string, public bool) (*clientLongPollLease, error) {
		return hub.acquire(context.Background(), testClientIdentity(tenantID, key, public))
	}
	leases := make([]*clientLongPollLease, 0, 4)
	admit := func(tenantID, key string, public bool) {
		t.Helper()
		lease, err := acquire(tenantID, key, public)
		if err != nil {
			t.Fatalf("acquire %s/%s: %v", tenantID, key, err)
		}
		leases = append(leases, lease)
	}
	reject := func(tenantID, key string, public bool, limit string) {
		t.Helper()
		if _, err := acquire(tenantID, key, public); !isTooManyLongPolls(err) {
			t.Fatalf("%s limit must reject %s/%s immediately, got %v", limit, tenantID, key, err)
		}
	}

	admit("tenant-a", "token-1", false)
	admit("tenant-a", "token-1", false)
	reject("tenant-a", "token-1", false, "credential")
	// 同一个值作为 publicKey 和 Token Key ID 是两个凭据。
	admit("tenant-a", "token-1", true)
	reject("tenant-a", "token-2", false, "tenant")
	admit("tenant-b", "token-1", false)
	reject("tenant-c", "token-1", false, "process")

	leases[0].release()
	leases[0].release()
	if total, _, _ := clientLongPollCounts(hub); total != 3 {
		t.Fatalf("a repeated release must return the slot exactly once, total=%d", total)
	}
	admit("tenant-c", "token-1", false)
	for _, lease := range leases {
		lease.release()
	}
	if total, tenants, credentials := clientLongPollCounts(hub); total != 0 || tenants != 0 || credentials != 0 {
		t.Fatalf("released slots leaked: total=%d tenants=%d credentials=%d", total, tenants, credentials)
	}
}

func TestClientLongPollHubRequiresManagedIdentity(t *testing.T) {
	hub := newClientLongPollHub(clientLongPollLimits{credential: 1, tenant: 1, process: 1}, time.Hour, time.Hour, idleReleaseScan, passThroughRefresh)
	if _, err := hub.acquire(context.Background(), model.ConfigCenterClientIdentity{TenantId: "tenant-a"}); err == nil {
		t.Fatal("an identity without a managed credential must not take a long poll slot")
	}
	if total, _, _ := clientLongPollCounts(hub); total != 0 {
		t.Fatalf("rejected identity took a slot, total=%d", total)
	}
}

// 同租户的全部等待者共用一个变更观察者：查询次数只随时间增长，不随等待者数量增长；发布变化后全部等待者被唤醒。
func TestClientReleaseWatchScansOncePerTenantAndWakesAllWaiters(t *testing.T) {
	const (
		scanInterval = 20 * time.Millisecond
		waiters      = 50
		namespaceID  = int64(7)
	)
	var (
		scans  atomic.Int32
		latest atomic.Int64
	)
	latest.Store(100)
	scan := func(_ context.Context, _ string) (map[int64]int64, error) {
		scans.Add(1)
		return map[int64]int64{namespaceID: latest.Load()}, nil
	}
	hub := newClientLongPollHub(clientLongPollLimits{credential: waiters, tenant: waiters, process: waiters}, scanInterval, time.Hour, scan, passThroughRefresh)
	identity := testClientIdentity("tenant-a", "token-1", false)
	subscriptions := []model.ConfigCenterClientNotification{{NamespaceName: "application", NotificationId: 100}}
	namespaceIDs := map[string][]int64{"application": {namespaceID}}

	type result struct {
		changed   []model.ConfigCenterClientNotification
		hasChange bool
		err       error
	}
	results := make(chan result, waiters)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for range waiters {
		lease, err := hub.acquire(ctx, identity)
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			defer lease.release()
			changed, hasChange, err := awaitClientNotifications(ctx, lease, identity, subscriptions, namespaceIDs, nil)
			results <- result{changed, hasChange, err}
		}()
	}
	if !waitForCondition(time.Second, func() bool { return scans.Load() > 0 }) {
		t.Fatal("tenant watcher did not start")
	}
	const idle = 200 * time.Millisecond
	before := scans.Load()
	time.Sleep(idle)
	if got, limit := scans.Load()-before, int32(idle/scanInterval)+3; got > limit {
		t.Fatalf("%d waiters caused %d scans in %s, want at most %d", waiters, got, idle, limit)
	}
	latest.Store(101)
	for range waiters {
		got := <-results
		if got.err != nil || !got.hasChange || len(got.changed) != 1 || got.changed[0].NotificationId != 101 {
			t.Fatalf("waiter result = %+v, want application=101", got)
		}
	}
	if !waitForCondition(time.Second, func() bool { total, tenants, _ := clientLongPollCounts(hub); return total == 0 && tenants == 0 }) {
		t.Fatal("slots or tenant watcher leaked after all waiters returned")
	}
	stopped := scans.Load()
	time.Sleep(5 * scanInterval)
	if scans.Load() > stopped+1 {
		t.Fatal("tenant watcher kept scanning after the last waiter left")
	}
}

func TestClientReleaseWatchOnlyWakesWaitersOnChange(t *testing.T) {
	watch := &clientReleaseWatch{cancel: func() {}, changed: make(chan struct{})}
	latest, first := watch.current()
	if latest != nil {
		t.Fatal("watch must report no result before the first scan")
	}
	watch.publish(nil)
	select {
	case <-first:
	default:
		t.Fatal("the first scan must wake waiters even when the tenant has no release message")
	}
	latest, second := watch.current()
	if latest == nil {
		t.Fatal("an empty first scan must still count as a result")
	}
	watch.publish(map[int64]int64{})
	select {
	case <-second:
		t.Fatal("an unchanged scan must not wake waiters")
	default:
	}
	watch.publish(map[int64]int64{1: 2})
	select {
	case <-second:
	default:
		t.Fatal("a changed scan must wake waiters")
	}
}

func TestAwaitClientNotificationsHonoursServerTimeout(t *testing.T) {
	hub := newClientLongPollHub(clientLongPollLimits{credential: 1, tenant: 1, process: 1}, 10*time.Millisecond, time.Hour, idleReleaseScan, passThroughRefresh)
	identity := testClientIdentity("tenant-a", "token-1", false)
	lease, err := hub.acquire(context.Background(), identity)
	if err != nil {
		t.Fatal(err)
	}
	func() {
		defer lease.release()
		changed, hasChange, err := awaitClientNotifications(context.Background(), lease, identity,
			[]model.ConfigCenterClientNotification{{NamespaceName: "application", NotificationId: 1}}, map[string][]int64{"application": {1}}, time.After(50*time.Millisecond))
		if err != nil || hasChange || changed == nil || len(changed) != 0 {
			t.Fatalf("timeout must answer 304 with no change, got changed=%v hasChange=%t err=%v", changed, hasChange, err)
		}
	}()
	if total, tenants, credentials := clientLongPollCounts(hub); total != 0 || tenants != 0 || credentials != 0 {
		t.Fatalf("timed out long poll leaked its slot: total=%d tenants=%d credentials=%d", total, tenants, credentials)
	}
}

// 同一凭据的长轮询共用授权复核：同时到期的复核只查一次库，有效期内复用成功结果，失败结果不复用。
func TestClientPermissionRecheckIsSharedPerCredential(t *testing.T) {
	const ttl = 50 * time.Millisecond
	var (
		refreshes atomic.Int32
		failNext  atomic.Bool
		gate      atomic.Pointer[chan struct{}]
	)
	openGate := make(chan struct{})
	close(openGate)
	gate.Store(&openGate)
	refresh := func(_ context.Context, access model.OpenAPIAccess, _ string) (model.OpenAPIAccess, error) {
		refreshes.Add(1)
		<-*gate.Load()
		if failNext.Load() {
			return access, errors.New("credential revoked")
		}
		return access, nil
	}
	const waiters = 20
	hub := newClientLongPollHub(clientLongPollLimits{credential: waiters + 1, tenant: waiters + 1, process: waiters + 1}, time.Hour, ttl, idleReleaseScan, refresh)
	identity := testClientIdentity("tenant-a", "token-1", false)
	leases := make([]*clientLongPollLease, 0, waiters)
	for range waiters {
		lease, err := hub.acquire(context.Background(), identity)
		if err != nil {
			t.Fatal(err)
		}
		leases = append(leases, lease)
	}
	defer func() {
		for _, lease := range leases {
			lease.release()
		}
	}()
	// recheckAll 让全部长轮询同时复核，复核在放行前保持进行中，模拟同一时刻到期。
	recheckAll := func() []error {
		round := make(chan struct{})
		gate.Store(&round)
		errs := make([]error, waiters)
		var group sync.WaitGroup
		for index, lease := range leases {
			group.Add(1)
			go func() {
				defer group.Done()
				_, errs[index] = lease.recheckPermission(context.Background(), *identity.ManagedAccess, systemopenapi.OpenAPIConfigSubscribe)
			}()
		}
		time.Sleep(20 * time.Millisecond)
		close(round)
		group.Wait()
		gate.Store(&openGate)
		return errs
	}

	for _, err := range recheckAll() {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := refreshes.Load(); got != 1 {
		t.Fatalf("%d concurrent rechecks of one credential ran %d refreshes, want 1", waiters, got)
	}
	if _, err := leases[0].recheckPermission(context.Background(), *identity.ManagedAccess, systemopenapi.OpenAPIConfigSubscribe); err != nil || refreshes.Load() != 1 {
		t.Fatalf("a fresh result must be reused within the recheck interval, refreshes=%d err=%v", refreshes.Load(), err)
	}

	time.Sleep(ttl)
	failNext.Store(true)
	for _, err := range recheckAll() {
		if err == nil {
			t.Fatal("a revoked credential must fail every waiting long poll")
		}
	}
	if got := refreshes.Load(); got != 2 {
		t.Fatalf("expired result must be refreshed once, refreshes=%d", got)
	}
	failNext.Store(false)
	if _, err := leases[0].recheckPermission(context.Background(), *identity.ManagedAccess, systemopenapi.OpenAPIConfigSubscribe); err != nil || refreshes.Load() != 3 {
		t.Fatalf("a failed result must not be reused, refreshes=%d err=%v", refreshes.Load(), err)
	}
}

func TestClientPermissionRecheckWaiterHonoursOwnCancellation(t *testing.T) {
	gate := make(chan struct{})
	refresh := func(_ context.Context, access model.OpenAPIAccess, _ string) (model.OpenAPIAccess, error) {
		<-gate
		return access, nil
	}
	hub := newClientLongPollHub(clientLongPollLimits{credential: 2, tenant: 2, process: 2}, time.Hour, time.Minute, idleReleaseScan, refresh)
	identity := testClientIdentity("tenant-a", "token-1", false)
	owner, err := hub.acquire(context.Background(), identity)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.release()
	waiter, err := hub.acquire(context.Background(), identity)
	if err != nil {
		t.Fatal(err)
	}
	defer waiter.release()
	ownerDone := make(chan error, 1)
	go func() {
		_, err := owner.recheckPermission(context.Background(), *identity.ManagedAccess, systemopenapi.OpenAPIConfigSubscribe)
		ownerDone <- err
	}()
	time.Sleep(20 * time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := waiter.recheckPermission(ctx, *identity.ManagedAccess, systemopenapi.OpenAPIConfigSubscribe); !errors.Is(err, context.Canceled) {
		t.Fatalf("a disconnected waiter must stop waiting for the shared recheck, got %v", err)
	}
	close(gate)
	if err := <-ownerDone; err != nil {
		t.Fatalf("the owner recheck must finish for the remaining long polls: %v", err)
	}
}

// publicKey 是公开的，任何人都能拿来挂长轮询：同一 IP、同一租户和本进程的公开长轮询各有上限，
// 用公开地址占满名额后，同租户和其他租户的 Token 客户端仍然连得上。
func TestClientLongPollHubKeepsRoomForTokensWhenPublicKeysFloodIt(t *testing.T) {
	hub := newClientLongPollHub(clientLongPollLimits{credential: 10, tenant: 4, process: 8,
		public: clientPublicPollLimits{perIP: 2, tenant: 2, process: 3}}, time.Hour, time.Hour, idleReleaseScan, passThroughRefresh)
	leases := make([]*clientLongPollLease, 0, 8)
	acquire := func(ip, tenantID, key string, public bool) error {
		ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: ip})
		lease, err := hub.acquire(ctx, testClientIdentity(tenantID, key, public))
		if err == nil {
			leases = append(leases, lease)
		}
		return err
	}
	steps := []struct {
		ip, tenant, key string
		public, allowed bool
		why             string
	}{
		{"10.0.0.1", "tenant-a", "pub-a", true, true, "first public poll"},
		{"10.0.0.1", "tenant-a", "pub-a", true, true, "second public poll from the same IP"},
		{"10.0.0.1", "tenant-a", "pub-a", true, false, "a third public poll from one IP"},
		{"10.0.0.2", "tenant-a", "pub-a", true, false, "public polls beyond the tenant's public share"},
		{"10.0.0.2", "tenant-a", "token-a", false, true, "a token client of the same tenant"},
		{"10.0.0.2", "tenant-a", "token-a", false, true, "another token client of the same tenant"},
		{"10.0.0.3", "tenant-b", "pub-b", true, true, "public poll of another tenant"},
		{"10.0.0.4", "tenant-c", "pub-c", true, false, "public polls beyond the process's public share"},
		{"10.0.0.4", "tenant-c", "token-c", false, true, "a token client of another tenant"},
	}
	for _, step := range steps {
		err := acquire(step.ip, step.tenant, step.key, step.public)
		if step.allowed && err != nil {
			t.Fatalf("%s must be admitted, got %v", step.why, err)
		}
		if !step.allowed && !isTooManyLongPolls(err) {
			t.Fatalf("%s must be rejected immediately, got %v", step.why, err)
		}
	}
	for _, lease := range leases {
		lease.release()
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if hub.total != 0 || hub.publicTotal != 0 || len(hub.publicIPs) != 0 || len(hub.tenants) != 0 {
		t.Fatalf("released public slots leaked: total=%d public=%d ips=%d tenants=%d", hub.total, hub.publicTotal, len(hub.publicIPs), len(hub.tenants))
	}
}

// 公开长轮询的“同一 IP”上限按 clientip.Bucket 计数：同一 /64 内换 IPv6 地址仍占同一份名额，IPv4 仍按单个地址计。
func TestClientLongPollHubCountsPublicIPv6PollsPerSlash64(t *testing.T) {
	hub := newClientLongPollHub(clientLongPollLimits{credential: 10, tenant: 10, process: 10,
		public: clientPublicPollLimits{perIP: 2, tenant: 10, process: 10}}, time.Hour, time.Hour, idleReleaseScan, passThroughRefresh)
	leases := make([]*clientLongPollLease, 0, 6)
	acquire := func(ip string) error {
		ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: ip})
		lease, err := hub.acquire(ctx, testClientIdentity("tenant-a", "pub-a", true))
		if err == nil {
			leases = append(leases, lease)
		}
		return err
	}
	steps := []struct {
		ip      string
		allowed bool
		why     string
	}{
		{"2001:db8:1:2::1", true, "first address of a /64"},
		{"2001:db8:1:2::ffff", true, "second address of the same /64"},
		{"2001:db8:1:2:abcd::9", false, "a third address of the same /64"},
		{"2001:db8:1:3::1", true, "an address of the neighbouring /64"},
		{"10.0.0.1", true, "first IPv4 address"},
		{"10.0.0.2", true, "IPv4 addresses are counted one by one"},
	}
	for _, step := range steps {
		err := acquire(step.ip)
		if step.allowed && err != nil {
			t.Fatalf("%s must be admitted, got %v", step.why, err)
		}
		if !step.allowed && !isTooManyLongPolls(err) {
			t.Fatalf("%s must be rejected immediately, got %v", step.why, err)
		}
	}
	for _, lease := range leases {
		lease.release()
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if hub.publicTotal != 0 || len(hub.publicIPs) != 0 {
		t.Fatalf("released public slots leaked: public=%d ips=%v", hub.publicTotal, hub.publicIPs)
	}
}

// publicKey 任何人都拿得到：按生产上限，少数来源各自挂满自己能占的公开长轮询，也不能占满这个公开凭据的名额，
// 让其他来源使用同一个 publicKey 的客户端无法订阅。
func TestClientLongPollHubPublicKeyIsNotExhaustedByAFewSources(t *testing.T) {
	hub := newClientLongPollHub(clientLongPolls.limits, time.Hour, time.Hour, idleReleaseScan, passThroughRefresh)
	acquire := func(ip string) (*clientLongPollLease, error) {
		ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: ip})
		return hub.acquire(ctx, testClientIdentity("tenant-a", "pub-a", true))
	}
	leases := make([]*clientLongPollLease, 0, clientLongPollCredentialLimit)
	defer func() {
		for _, lease := range leases {
			lease.release()
		}
	}()
	const sources = 10
	for source := range sources {
		// 一半来源用 IPv4，另一半在各自的 /64 里不断换 IPv6 地址。
		for attempt := 0; ; attempt++ {
			ip := fmt.Sprintf("203.0.113.%d", source+1)
			if source%2 == 1 {
				ip = fmt.Sprintf("2001:db8:%x::%x", source, attempt+1)
			}
			lease, err := acquire(ip)
			if isTooManyLongPolls(err) {
				break
			}
			if err != nil {
				t.Fatalf("acquire from %s: %v", ip, err)
			}
			leases = append(leases, lease)
			if len(leases) > clientLongPollProcessLimit {
				t.Fatal("public long polls are not limited at all")
			}
		}
	}
	lease, err := acquire("198.51.100.7")
	if err != nil {
		t.Fatalf("%d sources holding %d public long polls locked every other source out of the publicKey: %v", sources, len(leases), err)
	}
	leases = append(leases, lease)
}

// 一个租户可以发布多个 publicKey：按生产上限，少数来源轮流用这些 publicKey 各自挂满，也不能占满这个租户的公开名额，
// 让这个租户其他来源的公开客户端无法订阅。
func TestClientLongPollHubTenantPublicShareIsNotExhaustedByAFewSources(t *testing.T) {
	hub := newClientLongPollHub(clientLongPolls.limits, time.Hour, time.Hour, idleReleaseScan, passThroughRefresh)
	acquire := func(ip, key string) (*clientLongPollLease, error) {
		ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: ip})
		return hub.acquire(ctx, testClientIdentity("tenant-a", key, true))
	}
	leases := make([]*clientLongPollLease, 0, clientLongPollTenantLimit)
	defer func() {
		for _, lease := range leases {
			lease.release()
		}
	}()
	const sources, publicKeys = 10, 20
	for source := range sources {
		ip := fmt.Sprintf("203.0.113.%d", source+1)
		for key := range publicKeys {
			for {
				lease, err := acquire(ip, fmt.Sprintf("pub-%d", key))
				if isTooManyLongPolls(err) {
					break
				}
				if err != nil {
					t.Fatalf("acquire from %s: %v", ip, err)
				}
				leases = append(leases, lease)
				if len(leases) > clientLongPollProcessLimit {
					t.Fatal("public long polls are not limited at all")
				}
			}
		}
	}
	lease, err := acquire("198.51.100.7", "pub-other")
	if err != nil {
		t.Fatalf("%d sources holding %d public long polls over %d publicKeys locked the tenant's other public clients out: %v", sources, len(leases), publicKeys, err)
	}
	leases = append(leases, lease)
}

// “同一 publicKey、同一 IP”上限按 clientip.Bucket 计数，只约束公开凭据：同一来源换一个公开凭据、Token 客户端和其他来源不受影响，
// 归还名额后来源计数清空。
func TestClientLongPollHubLimitsEachPublicKeyPerSource(t *testing.T) {
	hub := newClientLongPollHub(clientLongPollLimits{credential: 20, tenant: 40, process: 40,
		public: clientPublicPollLimits{perIP: 4, perCredentialIP: 2, tenant: 40, process: 40}}, time.Hour, time.Hour, idleReleaseScan, passThroughRefresh)
	leases := make([]*clientLongPollLease, 0, 16)
	acquire := func(ip, key string, public bool) error {
		ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: ip})
		lease, err := hub.acquire(ctx, testClientIdentity("tenant-a", key, public))
		if err == nil {
			leases = append(leases, lease)
		}
		return err
	}
	steps := []struct {
		ip, key         string
		public, allowed bool
		why             string
	}{
		{"10.0.0.1", "pub-a", true, true, "first poll of a publicKey from one IP"},
		{"10.0.0.1", "pub-a", true, true, "second poll of the publicKey from the same IP"},
		{"10.0.0.1", "pub-a", true, false, "a third poll of the publicKey from the same IP"},
		{"10.0.0.1", "pub-b", true, true, "another publicKey from the same IP"},
		{"10.0.0.2", "pub-a", true, true, "the publicKey from another IP"},
		{"2001:db8:1:2::1", "pub-a", true, true, "the publicKey from a /64"},
		{"2001:db8:1:2::ffff", "pub-a", true, true, "another address of the same /64"},
		{"2001:db8:1:2:abcd::9", "pub-a", true, false, "a third address of the same /64"},
		{"2001:db8:1:3::1", "pub-a", true, true, "the neighbouring /64"},
		{"10.0.0.1", "token-a", false, true, "a token client behind the same IP"},
		{"10.0.0.1", "token-a", false, true, "token clients are not limited per IP"},
		{"10.0.0.1", "token-a", false, true, "token clients are not limited per IP even beyond the public share"},
	}
	for _, step := range steps {
		err := acquire(step.ip, step.key, step.public)
		if step.allowed && err != nil {
			t.Fatalf("%s must be admitted, got %v", step.why, err)
		}
		if !step.allowed && !isTooManyLongPolls(err) {
			t.Fatalf("%s must be rejected immediately, got %v", step.why, err)
		}
	}
	// 归还一条后，同一来源可以再建立一条。
	leases[0].release()
	if err := acquire("10.0.0.1", "pub-a", true); err != nil {
		t.Fatalf("a released slot must be available to the same source again, got %v", err)
	}
	for _, lease := range leases {
		lease.release()
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if hub.total != 0 || hub.publicTotal != 0 || len(hub.publicIPs) != 0 || len(hub.credentials) != 0 || len(hub.tenants) != 0 {
		t.Fatalf("released slots leaked: total=%d public=%d ips=%v credentials=%d tenants=%d", hub.total, hub.publicTotal, hub.publicIPs, len(hub.credentials), len(hub.tenants))
	}
}

// “同一租户、同一 IP”上限由租户的全部 publicKey 合计，按 clientip.Bucket 计数，只约束公开长轮询：
// 其他租户和 Token 客户端不受影响，归还名额后来源计数清空。
func TestClientLongPollHubLimitsEachTenantsPublicKeysPerSource(t *testing.T) {
	hub := newClientLongPollHub(clientLongPollLimits{credential: 20, tenant: 40, process: 40,
		public: clientPublicPollLimits{perIP: 10, perCredentialIP: 2, perTenantIP: 3, tenant: 40, process: 40}}, time.Hour, time.Hour, idleReleaseScan, passThroughRefresh)
	leases := make([]*clientLongPollLease, 0, 16)
	acquire := func(ip, tenantID, key string, public bool) error {
		ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: ip})
		lease, err := hub.acquire(ctx, testClientIdentity(tenantID, key, public))
		if err == nil {
			leases = append(leases, lease)
		}
		return err
	}
	steps := []struct {
		ip, tenant, key string
		public, allowed bool
		why             string
	}{
		{"10.0.0.1", "tenant-a", "pub-a", true, true, "first public poll of the tenant from one IP"},
		{"10.0.0.1", "tenant-a", "pub-a", true, true, "second poll of the same publicKey"},
		{"10.0.0.1", "tenant-a", "pub-b", true, true, "another publicKey of the tenant"},
		{"10.0.0.1", "tenant-a", "pub-c", true, false, "a fourth public poll of the tenant from the same IP, over yet another publicKey"},
		{"2001:db8:1:2::1", "tenant-a", "pub-c", true, true, "the tenant from a /64"},
		{"2001:db8:1:2::2", "tenant-a", "pub-d", true, true, "another address and publicKey in the /64"},
		{"2001:db8:1:2::3", "tenant-a", "pub-e", true, true, "a third address and publicKey in the /64"},
		{"2001:db8:1:2::4", "tenant-a", "pub-f", true, false, "a fourth address and publicKey in the same /64"},
		{"10.0.0.1", "tenant-b", "pub-x", true, true, "another tenant from the same IP"},
		{"10.0.0.1", "tenant-a", "token-a", false, true, "a token client of the tenant behind the same IP"},
		{"10.0.0.1", "tenant-a", "token-a", false, true, "token clients are not limited per IP"},
	}
	for _, step := range steps {
		err := acquire(step.ip, step.tenant, step.key, step.public)
		if step.allowed && err != nil {
			t.Fatalf("%s must be admitted, got %v", step.why, err)
		}
		if !step.allowed && !isTooManyLongPolls(err) {
			t.Fatalf("%s must be rejected immediately, got %v", step.why, err)
		}
	}
	// 归还 pub-b 的一条后，同一来源可以用租户的其他 publicKey 再建立一条。
	leases[2].release()
	if err := acquire("10.0.0.1", "tenant-a", "pub-c", true); err != nil {
		t.Fatalf("a released tenant slot must be available to the same source again, got %v", err)
	}
	for _, lease := range leases {
		lease.release()
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if hub.total != 0 || hub.publicTotal != 0 || len(hub.publicIPs) != 0 || len(hub.credentials) != 0 || len(hub.tenants) != 0 {
		t.Fatalf("released slots leaked: total=%d public=%d ips=%v credentials=%d tenants=%d", hub.total, hub.publicTotal, hub.publicIPs, len(hub.credentials), len(hub.tenants))
	}
}

// 复核查库出错甚至 panic 时，这次复核也要结束：同一凭据之后的复核重新查库，不能一直等一个永远不会完成的结果。
func TestClientPermissionRecheckRecoversFromAPanickingRefresh(t *testing.T) {
	var calls atomic.Int32
	refresh := func(_ context.Context, access model.OpenAPIAccess, _ string) (model.OpenAPIAccess, error) {
		if calls.Add(1) == 1 {
			panic("refresh exploded")
		}
		return access, nil
	}
	hub := newClientLongPollHub(clientLongPollLimits{credential: 2, tenant: 2, process: 2}, time.Hour, time.Minute, idleReleaseScan, refresh)
	identity := testClientIdentity("tenant-a", "token-a", false)
	lease, err := hub.acquire(context.Background(), identity)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.release()
	func() {
		defer func() { _ = recover() }()
		_, _ = lease.recheckPermission(context.Background(), *identity.ManagedAccess, systemopenapi.OpenAPIConfigSubscribe)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := lease.recheckPermission(ctx, *identity.ManagedAccess, systemopenapi.OpenAPIConfigSubscribe); err != nil {
		t.Fatalf("a recheck after a panicking refresh must query again, got %v", err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("the second recheck must call refresh again, calls=%d", got)
	}
}
