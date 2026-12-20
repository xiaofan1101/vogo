package configcenter

import (
	"strings"
	"testing"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
)

func isReleaseErrorContaining(err error, message string) bool {
	return err != nil && strings.Contains(err.Error(), message)
}

// 全量发布、灰度发布和回滚共用同一个判断：生效后的内容与当前生效内容相同就拒绝，
// 不再为同一份内容复制新的发布快照、唤醒全部长轮询。
func TestReleasesRejectContentThatIsAlreadyEffectivePostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		ctx := fx.keeper
		publish := func(releaseType string, ips ...string) (int64, error) {
			draft, err := dao.ConfigNamespace.Ctx(ctx).TX(fx.tx).Where(do.ConfigNamespace{TenantId: fx.tenantID, Id: fx.sourceNamespace}).Value("draft_version")
			if err != nil {
				return 0, err
			}
			id, _, err := New().Publish(ctx, model.ConfigCenterPublishInput{
				NamespaceId: fx.sourceNamespace, ExpectedDraftVersion: draft.Int64(), Title: releaseType, ReleaseType: releaseType,
				GrayRule: model.ConfigCenterGrayRule{IPs: ips},
			})
			return id, err
		}
		rollback := func(releaseID int64) error {
			_, _, err := New().Rollback(ctx, model.ConfigCenterRollbackInput{ReleaseId: releaseID})
			return err
		}
		editTimeout := func(value string) error {
			// 回滚会按快照重写配置项，配置项 ID 随之变化，每次按键名找当前的 timeout。
			id, err := dao.ConfigItem.Ctx(ctx).TX(fx.tx).Where(do.ConfigItem{TenantId: fx.tenantID, NamespaceId: fx.sourceNamespace, Key: "timeout"}).Value("id")
			if err != nil {
				return err
			}
			_, err = New().ItemUpdate(ctx, model.ConfigCenterItemUpdateInput{Id: id.Int64(), ConfigCenterItemCreateInput: model.ConfigCenterItemCreateInput{NamespaceId: fx.sourceNamespace, Key: "timeout", Value: value, ValueType: "string"}})
			return err
		}
		const (
			unchanged         = "当前没有待发布的配置变更"
			grayUnchanged     = "灰度内容和规则与当前灰度版本相同"
			rollbackUnchanged = "目标版本的内容与当前生效版本相同"
		)

		first, err := publish("normal")
		if err != nil {
			return err
		}
		if _, err := publish("normal"); !isReleaseErrorContaining(err, unchanged) {
			t.Errorf("republishing the effective content must be rejected, got %v", err)
		}
		if _, err := publish("gray", "10.0.0.1"); !isReleaseErrorContaining(err, unchanged) {
			t.Errorf("a gray release identical to the full release must be rejected, got %v", err)
		}

		if err := editTimeout("5000"); err != nil {
			return err
		}
		if _, err := publish("gray", "10.0.0.1"); err != nil {
			return err
		}
		if _, err := publish("gray", "10.0.0.1"); !isReleaseErrorContaining(err, grayUnchanged) {
			t.Errorf("repeating the current gray release must be rejected, got %v", err)
		}
		// 规则规范化后比较：空白和重复项不算变化。
		if _, err := publish("gray", " 10.0.0.1 ", "10.0.0.1"); !isReleaseErrorContaining(err, grayUnchanged) {
			t.Errorf("a gray rule differing only in whitespace or duplicates must be rejected, got %v", err)
		}
		// 灰度范围变化是真实变更，顺序不同则不算。
		if _, err := publish("gray", "10.0.0.2", "10.0.0.1"); err != nil {
			t.Errorf("widening the gray rule must be accepted: %v", err)
		}
		if _, err := publish("gray", "10.0.0.1", "10.0.0.2"); !isReleaseErrorContaining(err, grayUnchanged) {
			t.Errorf("a gray rule differing only in order must be rejected, got %v", err)
		}

		second, err := publish("normal")
		if err != nil {
			return err
		}
		if err := rollback(first); err != nil {
			return err
		}
		// 回滚生成了新的发布记录，当前版本 ID 已不是 first，但内容相同，再次回滚到 first 必须拒绝。
		if err := rollback(first); !isReleaseErrorContaining(err, rollbackUnchanged) {
			t.Errorf("rolling back to the content that is already effective must be rejected, got %v", err)
		}
		if err := rollback(second); err != nil {
			t.Errorf("rolling back to different content must be accepted: %v", err)
		}
		if err := rollback(second); !isReleaseErrorContaining(err, rollbackUnchanged) {
			t.Errorf("repeating a rollback must be rejected, got %v", err)
		}
		// 全量发布和回滚都会结束当前灰度：灰度生效期间，回滚到与当前全量内容相同的版本仍是真实变更（灰度客户端回到全量），必须放行。
		if err := editTimeout("7000"); err != nil {
			return err
		}
		if _, err := publish("gray", "10.0.0.3"); err != nil {
			return err
		}
		if err := rollback(second); err != nil {
			t.Errorf("rolling back while a gray release is active must be accepted even if the full content is the same: %v", err)
		}
		gray, err := dao.ConfigNamespace.Ctx(ctx).TX(fx.tx).Where(do.ConfigNamespace{TenantId: fx.tenantID, Id: fx.sourceNamespace}).Value("current_gray_release_id")
		if err != nil {
			return err
		}
		if gray.Int64() != 0 {
			t.Errorf("the rollback must end the active gray release, current gray = %d", gray.Int64())
		}
		return nil
	})
}
