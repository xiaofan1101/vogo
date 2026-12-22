package identity

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 列表上直接启停身份源；停用与保存配置一样，让已签发的会话失效并收回目录授予的角色。
func TestIdentitySourceStatusSwitchRevokesSessionsAndGrantsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		sourceID, identityID, mappingID := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		for _, step := range []func() error{
			func() error {
				_, err := dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: sourceID, TenantId: tenant, Name: "测试目录", Kind: "ldap", Status: 1, Version: 1}).Insert()
				return err
			},
			func() error {
				_, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: identityID, TenantId: tenant, SourceId: sourceID, ExternalId: "ext-1", UserId: f.User, Username: f.Username, Status: "active", SourceVersion: 1, ValidUntil: gtime.NewFromTime(time.Now().Add(time.Hour))}).Insert()
				return err
			},
			func() error {
				_, err := dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Data(do.AdminIdentityMapping{Id: mappingID, TenantId: tenant, SourceId: sourceID, ExternalGroup: "group", RoleId: f.Role}).Insert()
				return err
			},
			func() error {
				_, err := dao.AdminIdentityRoleGrant.Ctx(ctx).TX(tx).Data(do.AdminIdentityRoleGrant{Id: snowflake.GenID(), TenantId: tenant, SourceId: sourceID, IdentityId: identityID, MappingId: mappingID, UserId: f.User, RoleId: f.Role}).Insert()
				return err
			},
		} {
			if err := step(); err != nil {
				return err
			}
		}
		before, err := systemsession.EnsureSessionVersionTx(ctx, tx, tenant, systemsession.SessionPrincipalAdmin, f.User)
		if err != nil {
			return err
		}
		if err := New().SetStatus(ctx, sourceID, 1, consts.StatusDisabled); err != nil {
			return err
		}
		source, err := dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{Id: sourceID}).Fields("status,version").One()
		if err != nil || source["status"].Int() != consts.StatusDisabled || source["version"].Int64() != 2 {
			return fmt.Errorf("disabling must store the status and a new version, got %v %v", source, err)
		}
		after, err := systemsession.EnsureSessionVersionTx(ctx, tx, tenant, systemsession.SessionPrincipalAdmin, f.User)
		if err != nil || after == before {
			return fmt.Errorf("disabling must expire sessions of bound accounts: %v", err)
		}
		grants, err := dao.AdminIdentityRoleGrant.Ctx(ctx).TX(tx).Where(do.AdminIdentityRoleGrant{TenantId: tenant, SourceId: sourceID}).Count()
		if err != nil || grants != 0 {
			return fmt.Errorf("disabling must withdraw directory role grants, got %d %v", grants, err)
		}
		if err := New().SetStatus(ctx, sourceID, 1, consts.StatusEnabled); err == nil {
			return fmt.Errorf("a stale version must be rejected")
		}
		if err := New().SetStatus(ctx, sourceID, 2, consts.StatusEnabled); err != nil {
			return err
		}
		return nil
	})
}

// 按身份源名称搜索不区分大小写。
func TestIdentitySourceNameSearchIgnoresCasePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := snowflake.GenID()
		name := fmt.Sprintf("LDAP 总部%d", id)
		if _, err := dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: id, TenantId: consts.DefaultTenantId, Name: name, Kind: "ldap", Status: 1, Version: 1}).Insert(); err != nil {
			return err
		}
		items, total, err := New().List(ctx, model.IdentityQuery{Keyword: strings.ToLower(name)})
		if err != nil || total != 1 || len(items) != 1 || items[0].Name != name {
			return fmt.Errorf("search results = %+v (total %d, err %v), want only %s", items, total, err, name)
		}
		return nil
	})
}
