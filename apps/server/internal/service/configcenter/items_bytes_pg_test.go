package configcenter

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

func isConfigValueTooLargeError(err error) bool {
	return err != nil && strings.Contains(err.Error(), fmt.Sprintf("配置值不能超过 %d KiB", configItemValueMaxBytes>>10))
}

func isConfigRemarkTooLongError(err error) bool {
	return err != nil && strings.Contains(err.Error(), fmt.Sprintf("配置备注不能超过 %d 个字符", configItemRemarkMaxChars))
}

func isNamespaceBytesLimitError(err error) bool {
	return err != nil && strings.Contains(err.Error(), fmt.Sprintf("每个命名空间的配置内容最多 %d MiB", configNamespaceMaxBytes>>20))
}

// namespaceStoredBytes 按键、存储值和备注的字节数统计命名空间里未删除的配置项。
func namespaceStoredBytes(ctx context.Context, tx gdb.TX, tenantID string, namespaceID int64) (int, error) {
	value, err := tx.Ctx(ctx).GetValue(`SELECT COALESCE(SUM(octet_length(key)+octet_length(value)+octet_length(remark)),0)
		FROM config_item WHERE tenant_id=$1 AND namespace_id=$2 AND deleted_at IS NULL`, tenantID, namespaceID)
	return value.Int(), err
}

// fillNamespaceBytes 直接写入填充配置项，让命名空间距字节上限只剩 free 字节。
func fillNamespaceBytes(ctx context.Context, tx gdb.TX, tenantID string, namespaceID int64, free int) error {
	used, err := namespaceStoredBytes(ctx, tx, tenantID, namespaceID)
	if err != nil {
		return err
	}
	const keyBytes = len("fill.0000")
	remaining := configNamespaceMaxBytes - free - used
	rowCount := (remaining + keyBytes + configItemValueMaxBytes - 1) / (keyBytes + configItemValueMaxBytes)
	valueBytes := remaining - rowCount*keyBytes
	if rowCount <= 0 || valueBytes < 0 {
		return fmt.Errorf("namespace already uses %d bytes, cannot leave %d bytes free", used, free)
	}
	rows := make([]do.ConfigItem, 0, rowCount)
	for i := 0; i < rowCount; i++ {
		size := min(configItemValueMaxBytes, valueBytes)
		valueBytes -= size
		rows = append(rows, do.ConfigItem{
			Id: snowflake.GenID(), TenantId: tenantID, NamespaceId: namespaceID, Key: fmt.Sprintf("fill.%04d", i),
			Value: strings.Repeat("f", size), ValueType: "text", Status: 1,
		})
	}
	_, err = dao.ConfigItem.Ctx(ctx).TX(tx).Data(rows).Batch(16).Insert()
	return err
}

// 单个配置值按字节、备注按字符有上限；命名空间内全部配置项的字节总数也有上限，
// 新增、修改、导入、同步和回收站恢复都不能让它超出。
func TestConfigItemWritesRespectByteLimitsPostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		ctx := fx.keeper
		create := func(key, value, remark string) (int64, error) {
			return New().ItemCreate(ctx, model.ConfigCenterItemCreateInput{NamespaceId: fx.sourceNamespace, Key: key, Value: value, ValueType: "text", Remark: remark})
		}
		update := func(id int64, key, value, remark string) (int64, error) {
			return New().ItemUpdate(ctx, model.ConfigCenterItemUpdateInput{Id: id, ConfigCenterItemCreateInput: model.ConfigCenterItemCreateInput{NamespaceId: fx.sourceNamespace, Key: key, Value: value, ValueType: "text", Remark: remark}})
		}
		importItems := func(items ...model.ConfigCenterImportItem) error {
			_, err := New().ItemImport(ctx, fx.sourceNamespace, "cover", items)
			return err
		}
		oversized := strings.Repeat("v", configItemValueMaxBytes+1)

		if _, err := create("big.ascii", oversized, ""); !isConfigValueTooLargeError(err) {
			t.Errorf("a value over %d bytes must be rejected, got %v", configItemValueMaxBytes, err)
		}
		// 按 UTF-8 字节计：字符数不到上限的中文也会超出。
		if _, err := create("big.cjk", strings.Repeat("值", configItemValueMaxBytes/3+1), ""); !isConfigValueTooLargeError(err) {
			t.Errorf("a multi-byte value over %d bytes must be rejected, got %v", configItemValueMaxBytes, err)
		}
		if _, err := create("long.remark", "1", strings.Repeat("备", configItemRemarkMaxChars+1)); !isConfigRemarkTooLongError(err) {
			t.Errorf("a remark over %d characters must be rejected, got %v", configItemRemarkMaxChars, err)
		}
		if _, err := create("max.value", strings.Repeat("v", configItemValueMaxBytes), strings.Repeat("备", configItemRemarkMaxChars)); err != nil {
			t.Errorf("a value and a remark exactly at the limits must be accepted: %v", err)
		}
		// 导入逐条校验，任一条超限整批拒绝。
		if err := importItems(
			model.ConfigCenterImportItem{Key: "import.ok", Value: "1", ValueType: "string"},
			model.ConfigCenterImportItem{Key: "import.big", Value: oversized, ValueType: "text"},
		); !isConfigValueTooLargeError(err) {
			t.Errorf("an import holding an oversized value must be rejected, got %v", err)
		}
		if err := importItems(model.ConfigCenterImportItem{Key: "import.remark", Value: "1", ValueType: "string", Remark: strings.Repeat("备", configItemRemarkMaxChars+1)}); !isConfigRemarkTooLongError(err) {
			t.Errorf("an import holding an overlong remark must be rejected, got %v", err)
		}

		const free = 100
		if err := fillNamespaceBytes(ctx, fx.tx, fx.tenantID, fx.sourceNamespace, free); err != nil {
			return err
		}
		// 4 字节的键加 97 字节的值超出剩余的 100 字节；4 字节的键加 96 字节的值正好用完。
		if _, err := create("over", strings.Repeat("o", free-3), ""); !isNamespaceBytesLimitError(err) {
			t.Errorf("an item that overflows the namespace must be rejected, got %v", err)
		}
		fitsID, err := create("fits", strings.Repeat("a", free-4), "")
		if err != nil {
			t.Errorf("an item that exactly fills the namespace must be accepted: %v", err)
		}
		// 命名空间已满：让已有配置项变大、加长备注都会被拒绝；等长修改不受影响。
		if _, err := update(fitsID, "fits", strings.Repeat("b", free-3), ""); !isNamespaceBytesLimitError(err) {
			t.Errorf("growing an item of a full namespace must be rejected, got %v", err)
		}
		if _, err := update(fitsID, "fits", strings.Repeat("b", free-4), ""); err != nil {
			t.Errorf("an equal-size change in a full namespace must be accepted: %v", err)
		}
		if _, err := update(fx.sourcePlainItem, "timeout", "3000", "x"); !isNamespaceBytesLimitError(err) {
			t.Errorf("a longer remark in a full namespace must be rejected, got %v", err)
		}
		if err := importItems(model.ConfigCenterImportItem{Key: "fits", Value: strings.Repeat("c", free-4), ValueType: "text"}); err != nil {
			t.Errorf("an equal-size import into a full namespace must be accepted: %v", err)
		}
		if err := importItems(model.ConfigCenterImportItem{Key: "import.new", Value: "1", ValueType: "string"}); !isNamespaceBytesLimitError(err) {
			t.Errorf("an import that overflows the namespace must be rejected, got %v", err)
		}

		// 目标环境已有一项源命名空间没有的配置，把满额的源命名空间整体同步过去会超出；只同步一项不会。
		appID, err := dao.ConfigNamespace.Ctx(ctx).TX(fx.tx).Where(do.ConfigNamespace{TenantId: fx.tenantID, Id: fx.sourceNamespace}).Value("app_id")
		if err != nil {
			return err
		}
		targetNamespace := snowflake.GenID()
		if err := insertClientFixtures(ctx, fx.tx, []clientFixtureRow{
			{dao.ConfigNamespace.Table(), do.ConfigNamespace{Id: targetNamespace, TenantId: fx.tenantID, AppId: appID.Int64(), ClusterId: fx.targetCluster, Name: "application", Format: "properties", Status: 1}},
			{dao.ConfigItem.Table(), do.ConfigItem{Id: snowflake.GenID(), TenantId: fx.tenantID, NamespaceId: targetNamespace, Key: "target.only", Value: strings.Repeat("t", 200), ValueType: "string", Status: 1}},
		}); err != nil {
			return err
		}
		sync := func(itemIDs ...int64) error {
			_, err := New().ItemSync(ctx, model.ConfigCenterItemSyncInput{SourceNamespaceId: fx.sourceNamespace, TargetClusterIds: []int64{fx.targetCluster}, ItemIds: itemIDs, Strategy: "cover"})
			return err
		}
		if err := sync(); !isNamespaceBytesLimitError(err) {
			t.Errorf("synchronizing past the target namespace byte limit must be rejected, got %v", err)
		}
		if err := sync(fx.sourcePlainItem); err != nil {
			t.Errorf("synchronizing a small item must be accepted: %v", err)
		}

		// 回收站里的配置项恢复后回到草稿，同样占用字节额度。
		deletedID := snowflake.GenID()
		if _, err := dao.ConfigItem.Ctx(ctx).TX(fx.tx).Data(do.ConfigItem{
			Id: deletedID, TenantId: fx.tenantID, NamespaceId: fx.sourceNamespace, Key: "restored.key", Value: strings.Repeat("r", 50),
			ValueType: "text", Status: 1, DeletedAt: gtime.Now(),
		}).Insert(); err != nil {
			return err
		}
		restored := gdb.Record{
			"id": gvar.New(deletedID), "namespace_id": gvar.New(fx.sourceNamespace), "key": gvar.New("restored.key"),
			"value": gvar.New(strings.Repeat("r", 50)), "value_type": gvar.New("text"), "is_secret": gvar.New(false),
		}
		if err := prepareConfigRestorationTx(ctx, fx.tx, "config_item", restored); !isNamespaceBytesLimitError(err) {
			t.Errorf("restoring an item into a full namespace must be rejected, got %v", err)
		}
		if err := New().ItemDelete(ctx, fx.sourceNamespace, []int64{fitsID}); err != nil {
			return err
		}
		if err := prepareConfigRestorationTx(ctx, fx.tx, "config_item", restored); err != nil {
			t.Errorf("restoring an item once the namespace has room must be accepted: %v", err)
		}
		return nil
	})
}
