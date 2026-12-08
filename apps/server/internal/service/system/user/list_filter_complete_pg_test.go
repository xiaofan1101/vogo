package user

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/base/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
)

func TestUserListCompleteFiltersPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User, TenantId: consts.DefaultTenantId}).
			Data(do.AdminUser{Gender: 0, PostIds: "12,112", Sort: 0, Remark: "review 100%_done", UpdatedBy: f.Actor, UpdatedAt: gtime.New("2026-09-07T02:15:32.999999Z"), ValidFrom: gtime.New("2020-01-01T00:00:00Z"), ValidUntil: gtime.New("2021-01-01T00:00:00Z")}).Update(); err != nil {
			return err
		}
		values := map[string]any{"id": fmt.Sprint(f.User), "gender": "0", "postId": "12", "sort": map[string]string{"min": "0", "max": "0"}, "remark": "100%_", "updatedByName": f.Username + "_actor", "updatedAt": map[string]string{"from": "2026-09-07T10:15:32+08:00", "to": "2026-09-07T10:15:33+08:00"}, "validityState": "expired", "isPlatformSuperAdmin": false}
		query := func(page int) (*model.UserListOutput, error) {
			raw, _ := json.Marshal(values)
			return User().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: page, PageSize: 1, Filters: string(raw)})
		}
		result, err := query(1)
		if err != nil {
			return err
		}
		if result.Total != 1 || len(result.Items) != 1 || result.Items[0].Id != f.User {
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
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		permissions := `["system:user.validUntil:hidden"]`
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: f.Role, TenantId: consts.DefaultTenantId}).Data(do.AdminRole{FieldPermissions: gjson.New(permissions)}).Update(); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		for _, raw := range []string{`{"validityState":"expired"}`, `{"validUntil":{"from":"2020-01-01T00:00:00Z"}}`} {
			if _, err := User().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: 1, PageSize: 10, Filters: raw}); err == nil {
				return fmt.Errorf("hidden validity filter accepted")
			}
		}
		result, err := User().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: 1, PageSize: 10, Filters: fmt.Sprintf(`{"id":"%d"}`, f.Actor)})
		if err != nil {
			return err
		}
		if result.Total != 0 {
			return fmt.Errorf("ID predicate bypassed self data scope")
		}
		return nil
	})
}
