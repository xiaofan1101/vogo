package service

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/listfilter"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility"
)

func TestMemberListCompleteFiltersPermissionsPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		memberID := utility.GenID()
		businessID, err := generateMemberUserID()
		if err != nil {
			return err
		}
		username := fmt.Sprintf("complete_member_%d", memberID)
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: memberID, TenantId: consts.DefaultTenantId, UserId: businessID, Username: username, Password: "unusable-test-hash", Email: username + "@private.test", Gender: 0, Points: 0, Balance: 0, Status: 1, CreatedBy: f.user}).Insert(); err != nil {
			return err
		}
		input := &model.MemberListInput{Page: 1, PageSize: 10, Status: -1, Filters: fmt.Sprintf(`{"id":"%d","gender":0,"points":{"min":"0","max":"0"},"balance":{"min":"0","max":"0"}}`, memberID)}
		result, err := Member().listTx(ctx, tx, consts.DefaultTenantId, input)
		if err != nil {
			return err
		}
		if result.Total != 1 || len(result.Items) != 1 {
			return fmt.Errorf("member zero-value predicates did not match")
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: f.role, TenantId: consts.DefaultTenantId}).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"member:tenant-member.email:hidden", "member:tenant-member.points:hidden"})}).Update(); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.user})
		if _, err := Member().listTx(ctx, tx, consts.DefaultTenantId, input); err == nil {
			return fmt.Errorf("hidden member points filter accepted")
		}
		input.Filters = ""
		input.Keyword = username + "@private.test"
		result, err = Member().listTx(ctx, tx, consts.DefaultTenantId, input)
		if err != nil {
			return err
		}
		if result.Total != 0 {
			return fmt.Errorf("keyword searched a hidden member email")
		}
		input.Keyword = username
		result, err = Member().listTx(ctx, tx, consts.DefaultTenantId, input)
		if err != nil {
			return err
		}
		if result.Total != 1 {
			return fmt.Errorf("visible member username was not searchable")
		}
		for _, field := range result.SearchableFields {
			if field == "email" || field == "points" {
				return fmt.Errorf("hidden member field advertised as searchable")
			}
		}
		return nil
	})
}

func TestUserListCompleteFiltersPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.user, TenantId: consts.DefaultTenantId}).
			Data(do.AdminUser{Gender: 0, PostIds: "12,112", Sort: 0, Remark: "review 100%_done", UpdatedBy: f.actor, UpdatedAt: gtime.New("2026-09-07T02:15:32.999999Z"), ValidFrom: gtime.New("2020-01-01T00:00:00Z"), ValidUntil: gtime.New("2021-01-01T00:00:00Z")}).Update(); err != nil {
			return err
		}
		values := map[string]any{"id": fmt.Sprint(f.user), "gender": "0", "postId": "12", "sort": map[string]string{"min": "0", "max": "0"}, "remark": "100%_", "updatedByName": f.username + "_actor", "updatedAt": map[string]string{"from": "2026-09-07T10:15:32+08:00", "to": "2026-09-07T10:15:33+08:00"}, "validityState": "expired", "isPlatformSuperAdmin": false}
		query := func(page int) (*model.UserListOutput, error) {
			raw, _ := json.Marshal(values)
			return User().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: page, PageSize: 1, Filters: string(raw)})
		}
		result, err := query(1)
		if err != nil {
			return err
		}
		if result.Total != 1 || len(result.Items) != 1 || result.Items[0].Id != f.user {
			return fmt.Errorf("complete user predicates did not match: total=%d", result.Total)
		}
		result, err = query(2)
		if err != nil {
			return err
		}
		if result.Total != 1 || len(result.Items) != 0 {
			return fmt.Errorf("complete predicates count/page mismatch")
		}
		values["postId"] = "2"
		result, err = query(1)
		if err != nil {
			return err
		}
		if result.Total != 0 {
			return fmt.Errorf("CSV post filter matched a substring ID")
		}
		values["postId"] = "12"
		values["updatedAt"] = map[string]string{"from": "2026-09-07T02:15:32Z", "to": "2026-09-07T02:15:32.999999Z"}
		result, err = query(1)
		if err != nil {
			return err
		}
		if result.Total != 0 {
			return fmt.Errorf("exclusive upper bound included its endpoint")
		}
		return nil
	})
}

func TestUserListCompleteFiltersPermissionsPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		permissions := `["system:user.validUntil:hidden"]`
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: f.role, TenantId: consts.DefaultTenantId}).Data(do.AdminRole{FieldPermissions: gjson.New(permissions)}).Update(); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.user})
		for _, raw := range []string{`{"validityState":"expired"}`, `{"validUntil":{"from":"2020-01-01T00:00:00Z"}}`} {
			if _, err := User().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: 1, PageSize: 10, Filters: raw}); err == nil {
				return fmt.Errorf("hidden validity filter accepted")
			}
		}
		result, err := User().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: 1, PageSize: 10, Filters: fmt.Sprintf(`{"id":"%d"}`, f.actor)})
		if err != nil {
			return err
		}
		if result.Total != 0 {
			return fmt.Errorf("ID predicate bypassed self data scope")
		}
		return nil
	})
}

// Execute every catalog field against PostgreSQL, including expressions and
// subqueries. A UI field must not silently fail because its column/type is wrong.
func TestCompleteListFilterCatalogPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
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
