package configcenter

import (
	"fmt"
	"testing"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
)

// 需要审批的环境里，发布申请由另一个人审批：提交人不能审自己的申请；审批人驳回后申请变成 rejected，记下审批人和意见，
// 命名空间的生效版本不变；驳回后的申请不能再审，也不再挡住新的发布申请。防的是驳回的配置照样生效，或驳回后命名空间
// 一直卡在「有待审批的发布」。
func TestRejectedReleaseNeverTakesEffectPostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		ctx := fx.keeper
		env, err := dao.ConfigNamespace.Ctx(ctx).TX(fx.tx).As("n").InnerJoin("config_cluster c", "c.id=n.cluster_id AND c.tenant_id=n.tenant_id").
			Where("n.tenant_id", fx.tenantID).Where("n.id", fx.sourceNamespace).Value("c.environment_id")
		if err != nil {
			return err
		}
		if _, err = fx.tx.ExecContext(ctx, "UPDATE config_environment SET require_approval=true WHERE tenant_id=$1 AND id=$2", fx.tenantID, env.Int64()); err != nil {
			return err
		}
		currentRelease := func() (int64, error) {
			value, err := dao.ConfigNamespace.Ctx(ctx).TX(fx.tx).Where(do.ConfigNamespace{TenantId: fx.tenantID, Id: fx.sourceNamespace}).Value("current_release_id")
			return value.Int64(), err
		}
		before, err := currentRelease()
		if err != nil {
			return err
		}
		request, err := publishFixtureNamespace(fx, "normal")
		if err != nil {
			return err
		}
		if err := bizfixture.ExpectClientError(ConfigCenter().Review(fx.keeper, model.ConfigCenterReviewInput{ReleaseId: request, Approve: false}), "config_center.release_self_review"); err != nil {
			return fmt.Errorf("the requester reviewing its own release: %w", err)
		}
		if err := ConfigCenter().Review(fx.plain, model.ConfigCenterReviewInput{ReleaseId: request, Approve: false, Comment: " 超时时间不对 "}); err != nil {
			return fmt.Errorf("another user rejecting the release: %w", err)
		}
		release, err := dao.ConfigRelease.Ctx(ctx).TX(fx.tx).Where(do.ConfigRelease{TenantId: fx.tenantID, Id: request}).Fields("status,reviewed_by,review_comment,reviewed_at").One()
		if err != nil {
			return err
		}
		if release["status"].String() != "rejected" || release["reviewed_by"].Int64() != userIDFromContext(fx.plain) ||
			release["review_comment"].String() != "超时时间不对" || release["reviewed_at"].IsEmpty() {
			return fmt.Errorf("the rejected release = %v, want rejected by the reviewer with the trimmed comment", release.Map())
		}
		if after, err := currentRelease(); err != nil || after != before {
			return fmt.Errorf("rejecting moved the namespace's current release from %d to %d (err=%v)", before, after, err)
		}
		if err := bizfixture.ExpectClientError(ConfigCenter().Review(fx.plain, model.ConfigCenterReviewInput{ReleaseId: request, Approve: true}), "config_center.release_already_reviewed"); err != nil {
			return fmt.Errorf("approving a rejected release: %w", err)
		}
		if _, err := publishFixtureNamespace(fx, "normal"); err != nil {
			return fmt.Errorf("a rejected release must not block the next publish request: %w", err)
		}
		return nil
	})
}
