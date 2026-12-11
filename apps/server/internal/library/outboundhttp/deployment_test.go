package outboundhttp

import (
	"context"
	"testing"
)

// 部署允许访问的内网地址和网段换上后立即生效；没设置时不放行内网；SMTP 等非 HTTP 拨号只认网段，不认 HTTP Origin；
// 无效的值（例如旧备份里的）不换上，沿用原来的设置。
func TestDeploymentAllowlist(t *testing.T) {
	ctx := context.Background()
	previous := deployment.Load()
	t.Cleanup(func() { deployment.Store(previous) })
	deployment.Store(nil)
	if err := DeploymentPolicy().ValidateURL(ctx, "http://10.1.2.3:9000/bucket"); err == nil {
		t.Fatal("private endpoints must be rejected before an allowlist is set")
	}

	if err := SetDeploymentAllowlist([]string{"http://10.1.2.3:9000"}, []string{"10.20.0.0/16"}); err != nil {
		t.Fatal(err)
	}
	for _, rawURL := range []string{"http://10.1.2.3:9000/bucket", "https://10.20.3.4/bucket"} {
		if err := DeploymentPolicy().ValidateURL(ctx, rawURL); err != nil {
			t.Fatalf("%s must be allowed by the deployment allowlist: %v", rawURL, err)
		}
	}
	if err := DeploymentDialPolicy().ValidateURL(ctx, "http://10.1.2.3:9000/bucket"); err == nil {
		t.Fatal("an HTTP origin grant must not authorize SMTP dialing")
	}
	if err := DeploymentDialPolicy().ValidateURL(ctx, "https://10.20.3.4/"); err != nil {
		t.Fatalf("the deployment CIDR must allow SMTP dialing: %v", err)
	}

	if err := SetDeploymentAllowlist(nil, []string{"not-a-cidr"}); err == nil {
		t.Fatal("an invalid CIDR must be rejected")
	}
	if err := DeploymentPolicy().ValidateURL(ctx, "https://10.20.3.4/bucket"); err != nil {
		t.Fatalf("an invalid value must keep the current allowlist: %v", err)
	}
	if err := SetDeploymentAllowlist(nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := DeploymentPolicy().ValidateURL(ctx, "https://10.20.3.4/bucket"); err == nil {
		t.Fatal("a cleared allowlist must take effect immediately")
	}
}
