package tenant

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

func TestReadonlyQuotaCannotBeChangedOrClearedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		// 用真实的配额项：未知配额项会先被入参校验拒绝，测不到字段权限。
		key := "max_users"
		if _, err := dbmodel.PublicTX(ctx, tx, dao.TenantQuota).Data(do.TenantQuota{Id: fmt.Sprint(utility.GenID()), TenantId: consts.DefaultTenantId, QuotaKey: key, QuotaValue: 17}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where("id", f.Role).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"tenant:quota.quotaValue:readonly"})}).Update(); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		changed := int64(18)
		for _, value := range []*int64{&changed, nil} {
			if err := Tenant().QuotaEdit(ctx, &model.TenantQuotaEditInput{TenantId: consts.DefaultTenantId, Quotas: []model.TenantQuotaParam{{Key: key, Value: value}}}); err == nil {
				return errors.New("readonly quota changed")
			}
		}
		row, err := dbmodel.PublicTX(ctx, tx, dao.TenantQuota).Where(do.TenantQuota{TenantId: consts.DefaultTenantId, QuotaKey: key}).One()
		if err != nil {
			return err
		}
		if row["quota_value"].Int64() != 17 {
			return errors.New("denied quota write persisted")
		}
		return nil
	})
}
