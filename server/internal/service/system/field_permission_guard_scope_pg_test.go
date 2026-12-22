package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/util/gconv"

	noticev1 "vogo/api/admin/system/notice/v1"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 编辑通知时投递设置以 JSON 字符串提交：GoFrame 把字符串反序列化进 NoticeDeliverySettingsInput，键名按大小写折叠匹配，
// 同一对象里重复的 map 键还会合并。守卫若只按精确键名在字符串里找值，库里存的是 '{}' 时 Channels 会被当作未提交并原样回填，
// 重复的 smsVariables 只看到最后一次。两种写法都必须以参数错误拒绝，绑定结果不能越过只读限制。
func TestFieldGuardExpandsNestedJSONStringsOnEditPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		route := fieldpolicy.Catalog.Routes["POST /admin/notice/update"]
		restricted := fieldpolicy.With(ctx, fieldpolicy.New([]string{
			"system:notice.deliverySettings.channels:readonly",
			"system:notice.deliverySettings.smsVariables:readonly",
		}), route.Resource)
		failures := []string{}
		for _, tc := range []struct {
			name     string
			stored   map[string]any
			settings string
		}{
			{"aliased key over empty settings", map[string]any{}, `{"Channels":["sms","email"]}`},
			{"repeated map key", map[string]any{"channels": []string{"inbox"}, "smsVariables": map[string]string{"b": "2"}},
				`{"channels":["inbox"],"smsVariables":{"a":"1"},"smsVariables":{"b":"2"}}`},
		} {
			id := snowflake.GenID()
			if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{
				Id: id, TenantId: consts.DefaultTenantId, Title: "t", Content: "c", Status: 1, TargetType: "all",
				DeliverySettings: gjson.New(tc.stored), CreatedBy: f.Actor,
			}).Insert(); err != nil {
				return err
			}
			params := map[string]any{"id": fmt.Sprint(id), "title": "t", "content": "c", "deliverySettings": tc.settings}
			restored, err := systemaccess.PrepareFieldParams(restricted, route, params)
			if gerror.Code(err).Code() == consts.CodeParamInvalid {
				continue
			}
			bound := map[string]any{}
			for key, value := range params {
				bound[key] = value
			}
			for key, value := range restored {
				bound[key] = value
			}
			var req noticev1.UpdateReq
			_ = gconv.Struct(bound, &req)
			failures = append(failures, fmt.Sprintf("%s: want a parameter error, got err=%v and GoFrame binds %+v over stored %v", tc.name, err, req.DeliverySettings, tc.stored))
		}
		if len(failures) > 0 {
			return fmt.Errorf("%s", strings.Join(failures, "; "))
		}
		return nil
	})
}

// 字段守卫只对操作人数据范围内的记录比对字段。范围外的记录若也比对只读字段，猜错返回「无权访问或修改所选字段」、
// 猜对才进入服务返回「无数据权限」，就能逐个确认范围外账号的手机号、状态、所在部门或范围外部门的名称。
// 守卫必须在比对任何字段之前返回服务层自己的范围检查结果：猜对猜错的响应完全相同，并与服务层一致。
func TestFieldGuardAnswersOutOfScopeRecordsLikeTheServicePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		// 操作人只有本人范围：f.User 和新建的部门都在范围外。
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, nil); err != nil {
			return err
		}
		dept := snowflake.GenID()
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: dept, TenantId: consts.DefaultTenantId, Name: "范围外部门", Status: 1, CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		// 会员按创建人判断数据范围：由范围外的 f.User 创建。
		member := snowflake.GenID()
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{
			Id: member, TenantId: consts.DefaultTenantId, UserId: fmt.Sprintf("m%09d", member%1_000_000_000),
			Username: fmt.Sprintf("scope_member_%d", member), Password: "unusable-test-hash", Nickname: "范围外会员", Status: 1, CreatedBy: f.User,
		}).Insert(); err != nil {
			return err
		}
		userScopeErr := systemaccess.CheckUserDataScopeAccessTx(ctx, tx, f.User)
		deptScopeErr := systemaccess.CheckDeptDataScopeAccess(ctx, dept)
		memberScopeErr := systemaccess.CheckCreatorDataScopeAccessTx(ctx, tx, "tenant_member", "m", member)
		if userScopeErr == nil || deptScopeErr == nil || memberScopeErr == nil {
			return fmt.Errorf("fixture records must be outside the actor's data scope, user=%v dept=%v member=%v", userScopeErr, deptScopeErr, memberScopeErr)
		}
		user, outsideDept, outsideMember := fmt.Sprint(f.User), fmt.Sprint(dept), fmt.Sprint(member)
		failures := []string{}
		for _, tc := range []struct {
			name, policy, route string
			right, wrong        map[string]any
			service             error
		}{
			{"user edit", "system:user.realName:readonly", "POST /admin/user/update",
				map[string]any{"id": user, "realName": "删除回归用户"}, map[string]any{"id": user, "realName": "猜错的姓名"}, userScopeErr},
			{"user status", "system:user.status:readonly", "POST /admin/user/status",
				map[string]any{"ids": []any{user}, "status": 1}, map[string]any{"ids": []any{user}, "status": 2}, userScopeErr},
			{"user dept", "system:user.deptId:readonly", "POST /admin/user/dept",
				map[string]any{"ids": []any{user}, "deptId": 0}, map[string]any{"ids": []any{user}, "deptId": outsideDept}, userScopeErr},
			{"dept edit", "system:dept.name:readonly", "POST /admin/dept/update",
				map[string]any{"id": outsideDept, "name": "范围外部门"}, map[string]any{"id": outsideDept, "name": "猜错的部门"}, deptScopeErr},
			{"member edit", "member:tenant-member.nickname:readonly", "POST /admin/member/update",
				map[string]any{"id": outsideMember, "nickname": "范围外会员"}, map[string]any{"id": outsideMember, "nickname": "猜错的昵称"}, memberScopeErr},
		} {
			route := fieldpolicy.Catalog.Routes[tc.route]
			restricted := fieldpolicy.With(ctx, fieldpolicy.New([]string{tc.policy}), route.Resource)
			_, rightErr := systemaccess.PrepareFieldParams(restricted, route, tc.right)
			_, wrongErr := systemaccess.PrepareFieldParams(restricted, route, tc.wrong)
			for guess, err := range map[string]error{"right": rightErr, "wrong": wrongErr} {
				if gerror.Code(err).Code() != gerror.Code(tc.service).Code() || fmt.Sprint(err) != fmt.Sprint(tc.service) {
					failures = append(failures, fmt.Sprintf("%s: a %s guess on an out-of-scope record must get the service's answer %q, got %v", tc.name, guess, tc.service.Error(), err))
				}
			}
		}

		if len(failures) > 0 {
			return fmt.Errorf("%s", strings.Join(failures, "; "))
		}
		// 范围内的记录照常比对：操作人自己的只读姓名猜错仍被拒绝，原值通过。
		route := fieldpolicy.Catalog.Routes["POST /admin/user/update"]
		restricted := fieldpolicy.With(ctx, fieldpolicy.New([]string{"system:user.realName:readonly"}), route.Resource)
		if _, err := systemaccess.PrepareFieldParams(restricted, route, map[string]any{"id": fmt.Sprint(f.Actor), "realName": "改掉的姓名"}); gerror.Code(err).Code() != consts.CodeNoPermission {
			return fmt.Errorf("changing an in-scope read-only field must still be denied, got %v", err)
		}
		if _, err := systemaccess.PrepareFieldParams(restricted, route, map[string]any{"id": fmt.Sprint(f.Actor), "realName": "删除回归用户"}); err != nil {
			return fmt.Errorf("submitting an in-scope read-only field unchanged must pass: %w", err)
		}
		return nil
	})
}

// 守卫在操作人所在租户读记录。平台路由按请求体里的 tenantId 写其他租户（如平台运行环境保存），守卫读不到那条记录；
// 读不到时若不比对就放行，受限的平台运维就能改写、清空其他租户记录上的只读字段。读不到的记录必须按无权拒绝。
func TestFieldGuardDeniesRecordsItCannotReadPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		route := fieldpolicy.Catalog.Routes["POST /admin/platform/agent-manager/environments/update"]
		if route.Resource == "" {
			return fmt.Errorf("platform runtime environment save route is missing from the field catalog")
		}
		restricted := fieldpolicy.With(ctx, fieldpolicy.New([]string{"agent-manager:environment.name:readonly"}), route.Resource)
		unseen := fmt.Sprint(snowflake.GenID())
		params := map[string]any{"tenantId": "another-tenant", "id": unseen, "code": "prod", "name": "改掉的名称"}
		if _, err := systemaccess.PrepareFieldParams(restricted, route, params); gerror.Code(err).Code() != consts.CodeNoPermission {
			return fmt.Errorf("a record the guard cannot read must be denied when read-only fields are restricted, got %v", err)
		}
		return nil
	})
}
