package tenant

import (
	"context"
	"errors"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
)

func TestReadonlyQuotaCannotBeChangedOrClearedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		// 用真实的配额项：未知配额项会先被入参校验拒绝，测不到字段权限。
		key := "max_users"
		if _, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: consts.DefaultTenantId}).Data(do.Tenant{QuotaMaxUsers: 17}).Update(); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where("id", f.Role).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"tenant.quotaOverrides:readonly"})}).Update(); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		changed := int64(18)
		for _, value := range []*int64{&changed, nil} {
			if err := Default().QuotaUpdate(ctx, &model.TenantQuotaUpdateInput{TenantId: consts.DefaultTenantId, Quotas: []model.TenantQuotaParam{{Key: key, Value: value}}}); err == nil {
				return errors.New("readonly quota changed")
			}
		}
		row, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: consts.DefaultTenantId}).Fields("quota_max_users").One()
		if err != nil {
			return err
		}
		if row["quota_max_users"].Int64() != 17 {
			return errors.New("denied quota write persisted")
		}
		return nil
	})
}
