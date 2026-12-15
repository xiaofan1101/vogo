package configcenter

import (
	"fmt"
	"testing"

	"vogo/internal/dao"
	"vogo/internal/model/do"
)

// 发布记录连了发起人、审核人两张后台账号表（左连接，只为显示名字）。GoFrame 会给连上的带软删除的表在 WHERE 里补
// 「未删除」条件，发起人的账号删掉以后，这条发布记录就从列表和详情里消失了。账号删了，发布记录照样要在。
func TestReleaseStaysVisibleAfterTheRequesterIsDeletedPostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		id, err := publishFixtureNamespace(fx, "normal")
		if err != nil {
			return err
		}
		requester, err := dao.ConfigRelease.Ctx(fx.keeper).TX(fx.tx).Where(do.ConfigRelease{TenantId: fx.tenantID, Id: id}).Value("requested_by")
		if err != nil {
			return err
		}
		if _, err = fx.tx.Exec("UPDATE shared.admin_user SET deleted_at = NOW() WHERE tenant_id = $1 AND id = $2", fx.tenantID, requester.Int64()); err != nil {
			return err
		}

		detail, err := ConfigCenter().ReleaseDetail(fx.keeper, id)

		if err != nil {
			return fmt.Errorf("发起人删除后发布详情应该照样能看：%w", err)
		}
		if detail.Release.Id != id {
			return fmt.Errorf("发布详情编号 %d，想要 %d", detail.Release.Id, id)
		}
		return nil
	})
}
