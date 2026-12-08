package configcenter

import (
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

func publishFixtureNamespace(fx configSecretScopeFixture, releaseType string) (int64, error) {
	draft, err := dao.ConfigNamespace.Ctx(fx.keeper).TX(fx.tx).Where(do.ConfigNamespace{TenantId: fx.tenantID, Id: fx.sourceNamespace}).Value("draft_version")
	if err != nil {
		return 0, err
	}
	id, _, err := ConfigCenter().Publish(fx.keeper, model.ConfigCenterPublishInput{NamespaceId: fx.sourceNamespace, ExpectedDraftVersion: draft.Int64(), Title: releaseType, ReleaseType: releaseType})
	return id, err
}

func editFixtureTimeout(fx configSecretScopeFixture, value string) error {
	id, err := dao.ConfigItem.Ctx(fx.keeper).TX(fx.tx).Where(do.ConfigItem{TenantId: fx.tenantID, NamespaceId: fx.sourceNamespace, Key: "timeout"}).Value("id")
	if err != nil {
		return err
	}
	_, err = ConfigCenter().ItemSave(fx.keeper, model.ConfigCenterItemSaveInput{Id: id.Int64(), NamespaceId: fx.sourceNamespace, Key: "timeout", Value: value, ValueType: "string"})
	return err
}

// 修复前每个命名空间保留 100 条发布记录的上限只在每小时的清理里执行：在两个版本之间交替回滚，一个账号每小时能写入几千份
// 完整快照，清理追不上。现在写入发布记录的同一事务里就清掉超出保留数的记录。
func TestReleaseRetentionIsEnforcedWhenAReleaseIsWrittenPostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		for version := 1; version <= ReleaseRetainedPerNamespace; version++ {
			if _, err := dao.ConfigRelease.Ctx(fx.keeper).TX(fx.tx).Data(do.ConfigRelease{Id: snowflake.GenID(), TenantId: fx.tenantID, NamespaceId: fx.sourceNamespace,
				ReleaseKey: fmt.Sprintf("growth-%d-%d", fx.sourceNamespace, version), Version: version, Title: "old", Checksum: fmt.Sprintf("old-%d", version),
				Status: "published", Snapshot: gjson.New(map[string]any{})}).Insert(); err != nil {
				return err
			}
		}
		if _, err := publishFixtureNamespace(fx, "normal"); err != nil {
			return err
		}
		count, err := dao.ConfigRelease.Ctx(fx.keeper).TX(fx.tx).Where(do.ConfigRelease{TenantId: fx.tenantID, NamespaceId: fx.sourceNamespace}).
			WhereIn("status", []string{"published", "stopped"}).Count()
		if err != nil {
			return err
		}
		if count > ReleaseRetainedPerNamespace {
			return fmt.Errorf("the namespace keeps %d releases right after a publish, the retention is %d", count, ReleaseRetainedPerNamespace)
		}
		return nil
	})
}

// 修复前每次回滚都把整个命名空间的配置项软删除再逐条插入，回收站里的行随回滚次数无限增长。现在按差异原地更新。
func TestRollbackUpdatesTheDraftInPlacePostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		first, err := publishFixtureNamespace(fx, "normal")
		if err != nil {
			return err
		}
		if err = editFixtureTimeout(fx, "5000"); err != nil {
			return err
		}
		second, err := publishFixtureNamespace(fx, "normal")
		if err != nil {
			return err
		}
		deleted := func() (int, error) {
			return dao.ConfigItem.Ctx(fx.keeper).TX(fx.tx).Unscoped().Where(do.ConfigItem{TenantId: fx.tenantID, NamespaceId: fx.sourceNamespace}).
				WhereNotNull("deleted_at").Count()
		}
		before, err := deleted()
		if err != nil {
			return err
		}
		for _, target := range []int64{first, second, first} {
			if _, _, err = ConfigCenter().Rollback(fx.keeper, model.ConfigCenterRollbackInput{ReleaseId: target}); err != nil {
				return err
			}
		}
		after, err := deleted()
		if err != nil {
			return err
		}
		if after != before {
			return fmt.Errorf("rolling back between versions with the same keys soft-deleted %d config items", after-before)
		}
		timeout, err := dao.ConfigItem.Ctx(fx.keeper).TX(fx.tx).Where(do.ConfigItem{TenantId: fx.tenantID, NamespaceId: fx.sourceNamespace, Key: "timeout"}).Value("value")
		if err != nil {
			return err
		}
		if timeout.String() != "3000" {
			return fmt.Errorf("the draft after rolling back to the first release has timeout=%q, want 3000", timeout.String())
		}
		return nil
	})
}

// 发布详情的快照按原始 JSON 直接解码，差异要与两次发布之间的修改一致。
func TestReleaseDetailDiffsAgainstTheBaseReleasePostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		if _, err := publishFixtureNamespace(fx, "normal"); err != nil {
			return err
		}
		if err := editFixtureTimeout(fx, "5000"); err != nil {
			return err
		}
		second, err := publishFixtureNamespace(fx, "normal")
		if err != nil {
			return err
		}
		detail, err := ConfigCenter().ReleaseDetail(fx.keeper, second)
		if err != nil {
			return err
		}
		changed := map[string]model.ConfigCenterReleaseDiffItem{}
		for _, item := range detail.Diff {
			if item.Change != "none" && item.Change != "" {
				changed[item.Key] = item
			}
		}
		timeout, ok := changed["timeout"]
		if len(changed) != 1 || !ok || timeout.OldValue != "3000" || timeout.NewValue != "5000" {
			return fmt.Errorf("release detail diff = %+v, want only timeout 3000 -> 5000", detail.Diff)
		}
		return nil
	})
}
