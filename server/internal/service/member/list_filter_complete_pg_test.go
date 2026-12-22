package member

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func TestMemberListCompleteFiltersPermissionsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		memberID := snowflake.GenID()
		businessID, err := generateMemberUserID()
		if err != nil {
			return err
		}
		username := fmt.Sprintf("complete_member_%d", memberID)
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: memberID, TenantId: consts.DefaultTenantId, UserId: businessID, Username: username, Password: "unusable-test-hash", Email: username + "@private.test", Gender: 0, Points: 0, Balance: 0, Status: 1, CreatedBy: f.User}).Insert(); err != nil {
			return err
		}
		input := &model.MemberListInput{Page: 1, PageSize: 10, Status: -1, Filters: fmt.Sprintf(`{"id":"%d","gender":0,"points":{"min":"0","max":"0"},"balance":{"min":"0","max":"0"}}`, memberID)}
		result, err := NewMemberService().listTx(ctx, tx, consts.DefaultTenantId, input, memberListOptions{withTotal: true})
		if err != nil {
			return err
		}
		if result.Total != 1 || len(result.Items) != 1 {
			return fmt.Errorf("member zero-value predicates did not match")
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: f.Role, TenantId: consts.DefaultTenantId}).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"member:tenant-member.email:hidden", "member:tenant-member.points:hidden"})}).Update(); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		if _, err := NewMemberService().listTx(ctx, tx, consts.DefaultTenantId, input, memberListOptions{withTotal: true}); err == nil {
			return fmt.Errorf("hidden member points filter accepted")
		}
		input.Filters = ""
		input.Keyword = username + "@private.test"
		result, err = NewMemberService().listTx(ctx, tx, consts.DefaultTenantId, input, memberListOptions{withTotal: true})
		if err != nil {
			return err
		}
		if result.Total != 0 {
			return fmt.Errorf("keyword searched a hidden member email")
		}
		input.Keyword = username
		result, err = NewMemberService().listTx(ctx, tx, consts.DefaultTenantId, input, memberListOptions{withTotal: true})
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
