package member

import (
	"testing"

	"github.com/gogf/gf/v2/util/gmode"
)

// 开发模式下本机地址（localhost、127.0.0.1，任意端口）都算平台租户，本地跑会员门户不用配置；
// 生产模式不认本机地址，否则线上请求把 Host 写成 localhost 就能按平台租户走 http 来源。
func TestMemberDevTenantMapsLocalhostOnlyOutsideProduct(t *testing.T) {
	previousMode := gmode.Mode()
	t.Cleanup(func() { gmode.Set(previousMode) })

	gmode.Set(gmode.DEVELOP)
	for host, want := range map[string]string{
		"localhost:5178": "default", "LOCALHOST:9000": "default", "127.0.0.1:5178": "default", "localhost": "default",
		"portal.example.com": "", "10.0.0.8:5178": "",
	} {
		if got := memberDevTenant(host); got != want {
			t.Errorf("develop: memberDevTenant(%q) = %q, want %q", host, got, want)
		}
	}
	gmode.Set(gmode.PRODUCT)
	if got := memberDevTenant("localhost:5178"); got != "" {
		t.Errorf("product: memberDevTenant must not map local hosts, got %q", got)
	}
}
