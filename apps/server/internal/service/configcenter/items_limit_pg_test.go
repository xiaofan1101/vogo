package configcenter

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

func isNamespaceItemLimitError(err error) bool {
	return err != nil && strings.Contains(err.Error(), fmt.Sprintf("最多 %d 个配置项", configItemNamespaceLimit))
}

// 命名空间的配置项总数有上限：新增、导入、同步和回收站恢复都不能让它超出；修改已有配置项不受影响。
func TestConfigItemWritesRespectNamespaceLimitPostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		ctx := fx.keeper
		// 源命名空间已有 timeout 和 db.password 两项，补满到上限。
		filler := make([]do.ConfigItem, 0, configItemNamespaceLimit-2)
		for i := 0; i < configItemNamespaceLimit-2; i++ {
			filler = append(filler, do.ConfigItem{Id: snowflake.GenID(), TenantId: fx.tenantID, NamespaceId: fx.sourceNamespace, Key: fmt.Sprintf("filler.%d", i), Value: "v", ValueType: "string", Status: 1})
		}
		if _, err := dao.ConfigItem.Ctx(ctx).TX(fx.tx).Data(filler).Batch(500).Insert(); err != nil {
			return err
		}

		if _, err := New().ItemCreate(ctx, model.ConfigCenterItemCreateInput{NamespaceId: fx.sourceNamespace, Key: "brand.new", Value: "1", ValueType: "string"}); !isNamespaceItemLimitError(err) {
			t.Errorf("adding an item to a full namespace must be rejected, got %v", err)
		}
		if _, err := New().ItemUpdate(ctx, model.ConfigCenterItemUpdateInput{Id: fx.sourcePlainItem, ConfigCenterItemCreateInput: model.ConfigCenterItemCreateInput{NamespaceId: fx.sourceNamespace, Key: "timeout", Value: "5000", ValueType: "number"}}); err != nil {
			t.Errorf("updating an existing item of a full namespace must be allowed: %v", err)
		}

		if _, err := New().ItemImport(ctx, fx.sourceNamespace, "cover", []model.ConfigCenterImportItem{
			{Key: "timeout", Value: "6000", ValueType: "number"}, {Key: "brand.new", Value: "1", ValueType: "string"},
		}); !isNamespaceItemLimitError(err) {
			t.Errorf("importing a new key into a full namespace must be rejected, got %v", err)
		}
		if changed, err := New().ItemImport(ctx, fx.sourceNamespace, "cover", []model.ConfigCenterImportItem{{Key: "timeout", Value: "6000", ValueType: "number"}}); err != nil || changed != 1 {
			t.Errorf("importing only existing keys into a full namespace must be allowed, changed=%d err=%v", changed, err)
		}

		// 目标环境已有一项源命名空间没有的配置，全量同步过去会超过上限；只同步已有的键不新增条目。
		appID, err := dao.ConfigNamespace.Ctx(ctx).TX(fx.tx).Where(do.ConfigNamespace{TenantId: fx.tenantID, Id: fx.sourceNamespace}).Value("app_id")
		if err != nil {
			return err
		}
		targetNamespace := snowflake.GenID()
		if err := insertClientFixtures(ctx, fx.tx, []clientFixtureRow{
			{dao.ConfigNamespace.Table(), do.ConfigNamespace{Id: targetNamespace, TenantId: fx.tenantID, AppId: appID.Int64(), ClusterId: fx.targetCluster, Name: "application", Format: "properties", Status: 1}},
			{dao.ConfigItem.Table(), do.ConfigItem{Id: snowflake.GenID(), TenantId: fx.tenantID, NamespaceId: targetNamespace, Key: "target.only", Value: "v", ValueType: "string", Status: 1}},
			{dao.ConfigItem.Table(), do.ConfigItem{Id: snowflake.GenID(), TenantId: fx.tenantID, NamespaceId: targetNamespace, Key: "timeout", Value: "1", ValueType: "number", Status: 1}},
		}); err != nil {
			return err
		}
		sync := func(itemIDs ...int64) error {
			_, err := New().ItemSync(ctx, model.ConfigCenterItemSyncInput{SourceNamespaceId: fx.sourceNamespace, TargetClusterIds: []int64{fx.targetCluster}, ItemIds: itemIDs, Strategy: "cover"})
			return err
		}
		if err := sync(); !isNamespaceItemLimitError(err) {
			t.Errorf("synchronizing past the target namespace limit must be rejected, got %v", err)
		}
		if err := sync(fx.sourcePlainItem); err != nil {
			t.Errorf("synchronizing keys the target already has must be allowed: %v", err)
		}

		restored := gdb.Record{
			"namespace_id": gvar.New(fx.sourceNamespace), "key": gvar.New("restored.key"), "value": gvar.New("v"),
			"value_type": gvar.New("string"), "is_secret": gvar.New(false),
		}
		if err := prepareConfigRestorationTx(ctx, fx.tx, "config_item", restored); !isNamespaceItemLimitError(err) {
			t.Errorf("restoring an item into a full namespace must be rejected, got %v", err)
		}
		if err := New().ItemDelete(ctx, fx.sourceNamespace, []int64{fx.sourcePlainItem}); err != nil {
			return err
		}
		if err := prepareConfigRestorationTx(ctx, fx.tx, "config_item", restored); err != nil {
			t.Errorf("restoring an item once the namespace has room must be allowed: %v", err)
		}
		if _, err := New().ItemCreate(ctx, model.ConfigCenterItemCreateInput{NamespaceId: fx.sourceNamespace, Key: "brand.new", Value: "1", ValueType: "string"}); err != nil {
			t.Errorf("adding an item once the namespace has room must be allowed: %v", err)
		}
		return nil
	})
}
