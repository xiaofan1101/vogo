package middleware

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
)

// 两个入口独立校验。共享管理权限的资源在两条路径上要求相同的一组权限。
var writePermissions = []struct {
	create, update string
	add, edit      []string
}{
	{"/admin/agent-manager/certificate-authorities/create", "/admin/agent-manager/certificate-authorities/update", []string{"agent-manager:ca:manage"}, []string{"agent-manager:ca:manage"}},
	{"/admin/agent-manager/configurations/create", "/admin/agent-manager/configurations/update", []string{"agent-manager:configuration:manage"}, []string{"agent-manager:configuration:manage"}},
	{"/admin/agent-manager/environments/create", "/admin/agent-manager/environments/update", []string{"agent-manager:environment:manage"}, []string{"agent-manager:environment:manage"}},
	{"/admin/cms/article/create", "/admin/cms/article/update", []string{"cms:article:add"}, []string{"cms:article:edit"}},
	{"/admin/cms/doc/category/create", "/admin/cms/doc/category/update", []string{"cms:doc:add"}, []string{"cms:doc:edit"}},
	{"/admin/cms/doc/create", "/admin/cms/doc/update", []string{"cms:doc:add"}, []string{"cms:doc:edit"}},
	{"/admin/config-center/apps/create", "/admin/config-center/apps/update", []string{"config-center:app:manage"}, []string{"config-center:app:manage"}},
	{"/admin/config-center/clusters/create", "/admin/config-center/clusters/update", []string{"config-center:namespace:manage"}, []string{"config-center:namespace:manage"}},
	{"/admin/config-center/environments/create", "/admin/config-center/environments/update", []string{"config-center:namespace:manage"}, []string{"config-center:namespace:manage"}},
	{"/admin/config-center/items/create", "/admin/config-center/items/update", []string{"config-center:item:edit"}, []string{"config-center:item:edit"}},
	{"/admin/config-center/namespace-links/create", "/admin/config-center/namespace-links/update", []string{"config-center:shared:manage"}, []string{"config-center:shared:manage"}},
	{"/admin/config-center/namespaces/create", "/admin/config-center/namespaces/update", []string{"config-center:namespace:manage"}, []string{"config-center:namespace:manage"}},
	{"/admin/cron/create", "/admin/cron/update", []string{"system:cron:add"}, []string{"system:cron:edit"}},
	{"/admin/dept/create", "/admin/dept/update", []string{"system:dept:add"}, []string{"system:dept:edit"}},
	{"/admin/dict-data/create", "/admin/dict-data/update", []string{"system:dict-data:add"}, []string{"system:dict-data:edit"}},
	{"/admin/dict-type/create", "/admin/dict-type/update", []string{"system:dict-type:add"}, []string{"system:dict-type:edit"}},
	{"/admin/flow-center/definitions/create", "/admin/flow-center/definitions/update", []string{"flow:definition:manage"}, []string{"flow:definition:manage"}},
	{"/admin/identity-source/create", "/admin/identity-source/update", []string{"system:identity-source:manage"}, []string{"system:identity-source:manage"}},
	{"/admin/job-center/alert-rules/create", "/admin/job-center/alert-rules/update", []string{"job-center:alert:manage"}, []string{"job-center:alert:manage"}},
	{"/admin/job-center/jobs/create", "/admin/job-center/jobs/update", []string{"job-center:job:add"}, []string{"job-center:job:edit"}},
	{"/admin/log-forward/create", "/admin/log-forward/update", []string{"monitor:log-forward:manage"}, []string{"monitor:log-forward:manage"}},
	{"/admin/member/create", "/admin/member/update", []string{"member:tenant-member:add"}, []string{"member:tenant-member:edit"}},
	{"/admin/member/group/create", "/admin/member/group/update", []string{"member:group:add"}, []string{"member:group:edit"}},
	{"/admin/member/level/create", "/admin/member/level/update", []string{"member:level:add"}, []string{"member:level:edit"}},
	{"/admin/member/menu/create", "/admin/member/menu/update", []string{"member:menu:manage"}, []string{"member:menu:manage"}},
	{"/admin/member/notice/create", "/admin/member/notice/update", []string{"member:notice:add"}, []string{"member:notice:edit"}},
	{"/admin/member/oauth/platform/apps/create", "/admin/member/oauth/platform/apps/update", []string{"platform:member-oauth-app:manage"}, []string{"platform:member-oauth-app:manage"}},
	{"/admin/member/oauth/providers/create", "/admin/member/oauth/providers/update", []string{"member:oauth-provider:manage"}, []string{"member:oauth-provider:manage"}},
	{"/admin/menu/create", "/admin/menu/update", []string{"system:menu:add"}, []string{"system:menu:edit"}},
	{"/admin/monitor/alert-rules/create", "/admin/monitor/alert-rules/update", []string{"monitor:alert-rule:manage"}, []string{"monitor:alert-rule:manage"}},
	{"/admin/notice/create", "/admin/notice/update", []string{"system:notice:add"}, []string{"system:notice:edit"}},
	{"/admin/notification-center/templates/create", "/admin/notification-center/templates/update", []string{"notification:template:manage"}, []string{"notification:template:manage"}},
	{"/admin/open-api/apis/create", "/admin/open-api/apis/update", []string{"open-api:api:manage"}, []string{"open-api:api:manage"}},
	{"/admin/open-api/tokens/create", "/admin/open-api/tokens/update", []string{"open-api:token:manage"}, []string{"open-api:token:manage"}},
	{"/admin/platform/agent-manager/environments/create", "/admin/platform/agent-manager/environments/update", []string{"agent-manager:environment:manage"}, []string{"agent-manager:environment:manage"}},
	{"/admin/platform/commerce/contract/create", "/admin/platform/commerce/contract/update", []string{"tenant:commerce:contract"}, []string{"tenant:commerce:contract"}},
	{"/admin/platform/gen/create", "/admin/platform/gen/update", []string{"dev:gen:edit"}, []string{"dev:gen:edit"}},
	{"/admin/platform/package/create", "/admin/platform/package/update", []string{"tenant:package:edit"}, []string{"tenant:package:edit"}},
	{"/admin/platform/tenant/create", "/admin/platform/tenant/update", []string{"tenant:edit"}, []string{"tenant:edit"}},
	{"/admin/post/create", "/admin/post/update", []string{"system:post:add"}, []string{"system:post:edit"}},
	{"/admin/role/permissions/create", "/admin/role/permissions/update", []string{"system:role:add"}, []string{"system:role:edit"}},
	{"/admin/sms/template/create", "/admin/sms/template/update", []string{"sms:template:manage"}, []string{"sms:template:manage"}},
	{"/admin/storage-config/create", "/admin/storage-config/update", []string{"system:storage-config:edit"}, []string{"system:storage-config:edit"}},
	{"/admin/user/create", "/admin/user/update", []string{"system:user:add"}, []string{"system:user:edit"}},
}

func TestWriteRoutePermissions(t *testing.T) {
	for _, tc := range writePermissions {
		t.Run(tc.create, func(t *testing.T) {
			for path, want := range map[string][]string{tc.create: tc.add, tc.update: tc.edit} {
				got, ok := permissionCodesForRoute(http.MethodPost, path)
				if !ok || !slices.Equal(got, want) {
					t.Fatalf("%s permission %v, want %v", path, got, want)
				}
			}
		})
	}
}

// 每个角色仅授予一个按钮，走生产的有效角色和菜单查询，检查两个方向。
// 共用同一组权限的接口应允许同一操作者进行两种操作。
func TestWriteRoutePermissionsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		for _, tc := range writePermissions {
			for _, grant := range []string{tc.add[0], tc.edit[0]} {
				if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{grant}); err != nil {
					return err
				}
				for path, expected := range map[string][]string{tc.create: tc.add, tc.update: tc.edit} {
					required, ok := permissionCodesForRoute(http.MethodPost, path)
					if !ok {
						return fmt.Errorf("missing permission rule: %s", path)
					}
					allowed, err := systemaccess.UserHasAnyAccessCodeTx(ctx, tx, consts.DefaultTenantId, f.Actor, required)
					if err != nil {
						return err
					}
					if allowed != slices.Contains(expected, grant) {
						return fmt.Errorf("%s granted only %s: allowed=%v", path, grant, allowed)
					}
				}
				if slices.Equal(tc.add, tc.edit) {
					break
				}
			}
		}
		return nil
	})
}
