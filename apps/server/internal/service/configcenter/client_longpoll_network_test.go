package configcenter

import (
	"context"
	"fmt"
	"testing"
	"time"

	"vogo/internal/library/bizctx"
)

// 拿到一个 /48 的攻击者能换出 65536 个 /64：“同一 publicKey”和“同一租户”的公开长轮询在 IP 桶之外再按网络桶（/48）限制，
// 同一 /48 内换 /64 也不能超过网络桶的名额；其他 /48、IPv4 和 Token 客户端不受影响，归还名额后网络桶计数清空。
func TestClientLongPollHubLimitsPublicPollsPerSlash48(t *testing.T) {
	hub := newClientLongPollHub(clientLongPollLimits{credential: 100, tenant: 100, process: 100,
		public: clientPublicPollLimits{perIP: 100, perCredentialIP: 2, perTenantIP: 3, perCredentialNetwork: 4, perTenantNetwork: 6, tenant: 100, process: 100}},
		time.Hour, time.Hour, idleReleaseScan, passThroughRefresh)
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
		{"2001:db8:1:1::1", "pub-a", true, true, "first poll of a publicKey from a /48"},
		{"2001:db8:1:1::2", "pub-a", true, true, "second poll from the same /64"},
		{"2001:db8:1:1::3", "pub-a", true, false, "a third poll from the same /64"},
		{"2001:db8:1:2::1", "pub-a", true, true, "the publicKey from another /64 of the /48"},
		{"2001:db8:1:2::2", "pub-a", true, true, "the publicKey fills its share of the /48"},
		{"2001:db8:1:3::1", "pub-a", true, false, "the publicKey from a fresh /64 of the same /48"},
		{"2001:db8:1:3::1", "pub-b", true, true, "another publicKey of the tenant from the /48"},
		{"2001:db8:1:4::1", "pub-c", true, true, "the tenant fills its public share of the /48"},
		{"2001:db8:1:5::1", "pub-d", true, false, "a fresh /64 and publicKey of the tenant in the same /48"},
		{"2001:db8:2::1", "pub-a", true, true, "the publicKey from another /48"},
		{"2001:db8:1:5::1", "token-a", false, true, "token clients are not limited per network"},
		{"10.0.0.1", "pub-a", true, true, "first poll from an IPv4 address"},
		{"10.0.0.1", "pub-a", true, true, "second poll from the IPv4 address"},
		{"10.0.0.1", "pub-a", true, false, "IPv4 addresses keep their per-address share"},
		{"10.0.0.2", "pub-a", true, true, "IPv4 addresses are counted one by one"},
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
	// 归还 /48 里的一条后，同一 /48 的新 /64 可以再建立一条。
	leases[0].release()
	if err := acquire("2001:db8:1:6::1", "pub-a", true); err != nil {
		t.Fatalf("a released network slot must be available to the same /48 again, got %v", err)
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

// 按生产上限：一个 /48 不断换 /64 挂公开长轮询，最多只能占网络桶的名额，不能占满这个公开凭据，
// 其他 /48 和 IPv4 来源使用同一个 publicKey 的客户端仍然订阅得上。
func TestClientLongPollHubPublicKeyIsNotExhaustedFromOneSlash48(t *testing.T) {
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
	for slash64 := 0; ; slash64++ {
		if slash64 > clientLongPollCredentialLimit {
			t.Fatal("public long polls from one /48 are not limited")
		}
		admitted := 0
		for {
			lease, err := acquire(fmt.Sprintf("2001:db8:1:%x::%x", slash64, admitted+1))
			if isTooManyLongPolls(err) {
				break
			}
			if err != nil {
				t.Fatalf("acquire: %v", err)
			}
			leases = append(leases, lease)
			admitted++
		}
		if admitted == 0 {
			break
		}
	}
	if want := min(clientPublicLongPollCredentialNetworkLimit, clientPublicLongPollTenantNetworkLimit); len(leases) != want {
		t.Fatalf("one /48 holds %d public long polls of the publicKey, want %d", len(leases), want)
	}
	for _, ip := range []string{"2001:db8:2::1", "203.0.113.7"} {
		lease, err := acquire(ip)
		if err != nil {
			t.Fatalf("one /48 holding %d public long polls locked %s out of the publicKey: %v", len(leases), ip, err)
		}
		leases = append(leases, lease)
	}
}
