package member

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/testutil/pgtest"
)

// 会员接口按请求的 Host 找租户：独立域名要能匹配到租户（大小写不敏感、可带端口），不匹配的域名报 unknown_member_site。
func TestMemberTenantForHostMatchesTenantDomain(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	domain := strings.ReplaceAll(tenantID, "_", "-") + ".member.example.test"
	if _, err := g.DB().Exec(ctx, `UPDATE public.tenant SET domain = $1 WHERE id = $2`, domain, tenantID); err != nil {
		t.Fatal(err)
	}

	got, err := memberTenantForHost(ctx, strings.ToUpper(domain)+":443")

	if err != nil || got != tenantID {
		t.Fatalf("memberTenantForHost(domain) = %q, %v; want tenant %q", got, err, tenantID)
	}
	if _, err = memberTenantForHost(ctx, "other-"+domain); err == nil || !strings.Contains(err.Error(), "unknown_member_site") {
		t.Fatalf("memberTenantForHost(unknown domain) error = %v; want unknown_member_site", err)
	}
}
