package content

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/listfilter"
	"vogo/internal/testutil/bizfixture"
)

// Execute every catalog field against PostgreSQL, including expressions and
// subqueries. A UI field must not silently fail because its column/type is wrong.
func TestCompleteListFilterCatalogPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		bases := map[string]*gdb.Model{
			"user": dao.AdminUser.Ctx(ctx).TX(tx).As("u").LeftJoin("admin_dept d", "d.id=u.dept_id AND d.tenant_id=u.tenant_id"),
			"role": dao.AdminRole.Ctx(ctx).TX(tx).As("r"), "post": dao.AdminPost.Ctx(ctx).TX(tx), "dictType": dao.SysDictType.Ctx(ctx).TX(tx), "dictData": dao.SysDictData.Ctx(ctx).TX(tx), "cron": dao.SysCron.Ctx(ctx).TX(tx), "notice": dao.AdminNotice.Ctx(ctx).TX(tx),
			"cmsCategory": dao.CmsCategory.Ctx(ctx).TX(tx).As("cat"), "cmsArticle": buildCmsArticleModel(ctx, tx, consts.DefaultTenantId, false), "cmsPage": dao.CmsPage.Ctx(ctx).TX(tx).As("p"), "cmsBlock": dao.CmsBlock.Ctx(ctx).TX(tx).As("b"),
			"member": dao.TenantMember.Ctx(ctx).TX(tx).As("m"), "memberLevel": dao.TenantMemberLevel.Ctx(ctx).TX(tx), "memberGroup": dao.TenantMemberGroup.Ctx(ctx).TX(tx), "memberNotice": dao.TenantMemberNotice.Ctx(ctx).TX(tx).As("n"), "memberPointsLog": dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).As("l"), "memberBalanceLog": dao.TenantMemberBalanceLog.Ctx(ctx).TX(tx).As("b"), "memberLoginLog": dao.TenantMemberLoginLog.Ctx(ctx).TX(tx), "memberCheckin": dao.TenantMemberCheckin.Ctx(ctx).TX(tx).As("c").LeftJoin("tenant_member m", "m.id=c.member_id AND m.tenant_id=c.tenant_id"),
			"smsTemplate": dao.SmsTemplate.Ctx(ctx).TX(tx), "smsVariable": dao.SmsVariable.Ctx(ctx).TX(tx), "smsLog": dao.SmsSendLog.Ctx(ctx).TX(tx), "tenantBackup": dao.TenantBackupRecord.Ctx(ctx).TX(tx),
			"job": dao.JobDefinition.Ctx(ctx).TX(tx).As("j"), "taskConfiguration": dao.AgentConfiguration.Ctx(ctx).TX(tx).As("c").LeftJoin("agent_runtime_environment e", "e.id=c.runtime_environment_id AND e.tenant_id=c.tenant_id"),
		}
		for resource, base := range bases {
			schema, err := listfilter.SchemaFor(ctx, tx, consts.DefaultTenantId, resource)
			if err != nil {
				return err
			}
			alias := listfilter.Catalog[resource].Alias
			if alias != "" {
				alias += "."
			}
			base = base.Where(alias+"tenant_id", consts.DefaultTenantId)
			for key, rule := range schema {
				var value any = "catalog_fixture"
				switch rule.Kind {
				case listfilter.ID:
					value = "0"
				case listfilter.Enum:
					value = rule.Choices[0]
				case listfilter.Boolean:
					value = false
				case listfilter.Integer, listfilter.Decimal:
					value = map[string]string{"min": "0", "max": "1"}
				case listfilter.Timestamp:
					value = map[string]string{"from": "2020-01-01T00:00:00Z", "to": "2021-01-01T00:00:00Z"}
				case listfilter.Date:
					value = map[string]string{"from": "2020-01-01", "to": "2021-01-01"}
				}
				raw, _ := json.Marshal(map[string]any{key: value})
				filter, err := listfilter.Compile(string(raw), schema, func(string) bool { return true })
				if err != nil {
					return fmt.Errorf("%s.%s: %w", resource, key, err)
				}
				if _, err := filter.Apply(base.Clone()).Count(); err != nil {
					return fmt.Errorf("catalog query %s.%s: %w", resource, key, err)
				}
			}
		}
		return nil
	})
}
