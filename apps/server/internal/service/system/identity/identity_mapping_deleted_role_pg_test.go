package identity

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/base/bizctx"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/directory"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/testutil/bizfixture"
)

// 角色映射指向的角色被删除后，修改身份源的其他设置仍能保存；只有这次新增的映射需要校验角色。
func TestIdentitySourceSavesAfterAMappedRoleIsDeletedPostgres(t *testing.T) {
	// 回调地址只认部署配置的前端地址或租户登记的域名，不看请求 Host。
	t.Setenv("VOGO_CORS_ALLOWED_ORIGINS", "http://localhost:8888")
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:8888"})
		role, err := bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf)
		if err != nil {
			return err
		}
		cfg := directory.Config{Kind: "oidc", AppID: "app", Secret: "secret", IssuerURL: "https://id.example", RedirectURL: "http://localhost:8888/admin/auth/identity-callback", AllowedGroups: []string{"staff"}, Federation: &directory.FederationConfig{AuthorizationURL: "https://id.example/authorize", TokenURL: "https://id.example/token", UserInfoURL: "https://id.example/me", Fields: directory.ClaimMapping{Subject: "/sub", Groups: "/groups"}}}
		in := model.IdentitySourceInput{Name: "Generic login", Kind: "oidc", Status: 1, SyncInterval: 300, StaleSeconds: 600, MaxRevokePercent: 20, Config: cfg, AutoCreate: true,
			Mappings: []model.IdentityMapping{{ExternalGroup: "staff", RoleId: role}}}
		id, err := IdentitySource().Save(ctx, in)
		if err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: bizctx.TenantID(ctx), Id: role}).Delete(); err != nil {
			return err
		}
		out, err := IdentitySource().Detail(ctx, id)
		if err != nil {
			return err
		}
		out.IdentitySourceInput.SyncInterval = 600
		_, err = IdentitySource().Save(ctx, out.IdentitySourceInput)
		return err
	})
}
