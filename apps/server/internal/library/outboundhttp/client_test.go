package outboundhttp

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestPolicyRejectsLocalMetadataAndPrivateAddressesByDefault(t *testing.T) {
	policy, err := NewPolicy(nil, nil)
	if err != nil {
		t.Fatalf("new policy: %v", err)
	}
	for _, rawURL := range []string{
		"http://127.0.0.1/service",
		"http://[::1]/service",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.5/minio",
		"http://172.16.1.5/minio",
		"http://192.168.1.5/minio",
		"http://100.64.0.5/minio",
		"http://198.18.0.5/minio",
		"http://192.0.0.5/minio",
		"http://[::ffff:100.64.0.5]/minio",
	} {
		if err := policy.ValidateURL(context.Background(), rawURL); err == nil {
			t.Fatalf("restricted endpoint was accepted: %s", rawURL)
		}
	}
}

func TestPolicyRejectsReservedDocumentationRanges(t *testing.T) {
	policy, err := NewPolicy(
		[]string{"http://203.0.113.5"},
		[]string{"192.0.2.0/24", "198.51.100.0/24"},
	)
	if err != nil {
		t.Fatalf("new policy: %v", err)
	}
	for _, rawURL := range []string{
		"http://192.0.2.1/object",
		"http://198.51.100.1/object",
		"http://203.0.113.5/object",
		"http://[2001:db8::1]/object",
	} {
		if err := policy.ValidateURL(context.Background(), rawURL); err == nil {
			t.Fatalf("reserved endpoint was accepted: %s", rawURL)
		}
	}
}

func TestPolicyAllowsPrivateEndpointOnlyByServerOriginOrCIDR(t *testing.T) {
	originPolicy, err := NewPolicy([]string{"http://10.1.2.3:9000"}, nil)
	if err != nil {
		t.Fatalf("new origin policy: %v", err)
	}
	if err := originPolicy.ValidateURL(context.Background(), "http://10.1.2.3:9000/bucket"); err != nil {
		t.Fatalf("allowlisted exact origin was rejected: %v", err)
	}
	if err := originPolicy.ValidateURL(context.Background(), "http://10.1.2.3:9001/bucket"); err == nil {
		t.Fatal("different private origin port must not inherit the allowlist")
	}

	cidrPolicy, err := NewPolicy(nil, []string{"10.20.0.0/16"})
	if err != nil {
		t.Fatalf("new CIDR policy: %v", err)
	}
	if err := cidrPolicy.ValidateURL(context.Background(), "https://10.20.3.4/bucket"); err != nil {
		t.Fatalf("allowlisted private CIDR was rejected: %v", err)
	}
	if err := cidrPolicy.ValidateURL(context.Background(), "https://10.21.3.4/bucket"); err == nil {
		t.Fatal("private IP outside the allowlisted CIDR was accepted")
	}
	cgnatPolicy, err := NewPolicy(nil, []string{"100.64.0.0/10"})
	if err != nil {
		t.Fatalf("new CGNAT policy: %v", err)
	}
	if err := cgnatPolicy.ValidateURL(context.Background(), "http://100.64.1.2:9000/bucket"); err != nil {
		t.Fatalf("explicitly allowlisted internal CGNAT endpoint was rejected: %v", err)
	}
}

func TestPolicyNeverAllowsLinkLocalMetadataEvenWhenMisconfigured(t *testing.T) {
	policy, err := NewPolicy([]string{"http://169.254.169.254"}, []string{"169.254.0.0/16"})
	if err != nil {
		t.Fatalf("new policy: %v", err)
	}
	if err := policy.ValidateURL(context.Background(), "http://169.254.169.254/latest/meta-data/"); err == nil {
		t.Fatal("metadata endpoint must remain blocked even when included in a private allowlist")
	}
}

func TestClientRevalidatesEveryRedirect(t *testing.T) {
	policy, err := NewPolicy(nil, nil)
	if err != nil {
		t.Fatalf("new policy: %v", err)
	}
	client := NewClient(policy, 2*time.Second)
	redirect, err := http.NewRequest(http.MethodGet, "http://127.0.0.1/private", nil)
	if err != nil {
		t.Fatalf("new redirect request: %v", err)
	}
	original, err := http.NewRequest(http.MethodGet, "https://public.example/object", nil)
	if err != nil {
		t.Fatalf("new original request: %v", err)
	}
	if err := client.CheckRedirect(redirect, []*http.Request{original}); err == nil {
		t.Fatal("redirect to a non-allowlisted private origin was followed")
	}
}

func TestPolicyRejectsMixedDNSAnswersAndDialRebinding(t *testing.T) {
	answers := [][]net.IPAddr{
		{{IP: net.ParseIP("8.8.8.8")}},
		{{IP: net.ParseIP("8.8.8.8")}},
		{{IP: net.ParseIP("127.0.0.1")}},
	}
	lookupCalls := 0
	policy, err := NewPolicyWithResolver(nil, nil, func(_ context.Context, _ string) ([]net.IPAddr, error) {
		index := lookupCalls
		if index >= len(answers) {
			index = len(answers) - 1
		}
		lookupCalls++
		return answers[index], nil
	})
	if err != nil {
		t.Fatalf("new policy: %v", err)
	}
	if err := policy.ValidateURL(context.Background(), "https://objects.example/bucket"); err != nil {
		t.Fatalf("first public resolution was rejected: %v", err)
	}
	client := NewClient(policy, 500*time.Millisecond)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://objects.example/bucket", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if _, err := client.Do(req); err == nil {
		t.Fatal("dial-time DNS rebinding to loopback was not rejected")
	}
}

func TestNonHTTPDialRejectsPrivateAndMixedDNS(t *testing.T) {
	policy, err := NewPolicyWithResolver(nil, nil, func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("8.8.8.8")}, {IP: net.ParseIP("127.0.0.1")}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, address := range []string{"127.0.0.1:25", "169.254.169.254:25", "mixed.fixture:587"} {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		connection, err := policy.DialContext(ctx, "tcp", address)
		cancel()
		if connection != nil {
			connection.Close()
			t.Fatal("unsafe address was dialed")
		}
		if err == nil {
			t.Fatal("unsafe DNS result accepted")
		}
	}
}

// 传输大对象时，响应头仍按短超时返回，但整个传输按传输超时计算，不会被响应头超时截断。
func TestTransferClientSeparatesHeaderAndTransferTimeouts(t *testing.T) {
	policy, err := NewPolicy(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := NewTransferClient(policy, 30*time.Second, 6*time.Hour)
	if client.Timeout != 6*time.Hour {
		t.Fatalf("transfer timeout = %s, want 6h", client.Timeout)
	}
	transport := client.Transport.(safeRoundTripper).next.(*http.Transport)
	if transport.ResponseHeaderTimeout != 30*time.Second {
		t.Fatalf("response header timeout = %s, want 30s", transport.ResponseHeaderTimeout)
	}
	if fallback := NewTransferClient(policy, 30*time.Second, time.Second); fallback.Timeout != 30*time.Second {
		t.Fatalf("a transfer timeout shorter than the header timeout must be raised, got %s", fallback.Timeout)
	}
}
