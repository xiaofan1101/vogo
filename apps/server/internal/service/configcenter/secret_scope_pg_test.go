package configcenter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemopenapi "vogo/internal/service/system/openapi"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// configSecretScopeFixture 两个操作人都能编辑全部字段，只有 keeper 持有“下发加密配置”。
type configSecretScopeFixture struct {
	plain, keeper context.Context
	tx            gdb.TX
	tenantID      string

	sourceNamespace, sourceSecretItem, sourcePlainItem int64
	targetCluster                                      int64
	sharedSecret, sharedPlain, sharedHistory           int64
	sharedRecycled, linkTargetCluster                  int64
	// 两个操作人都有「管理命名空间」：同步到目标环境要新建命名空间时需要它。
	plainRole, namespaceMenu int64
}

func withConfigSecretScopeFixture(t *testing.T, run func(fx configSecretScopeFixture) error) {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := restore(); err != nil {
			t.Error(err)
		}
	})
	tenantID := consts.DefaultTenantId
	plainUser, keeperUser := snowflake.GenID(), snowflake.GenID()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: plainUser})
	rollback := errors.New("rollback secret scope fixtures")
	err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		fx := configSecretScopeFixture{
			plain: ctx, keeper: bizctx.WithValues(ctx, bizctx.Values{UserID: keeperUser}), tx: tx, tenantID: tenantID,
			sourceNamespace: snowflake.GenID(), sourceSecretItem: snowflake.GenID(), sourcePlainItem: snowflake.GenID(), targetCluster: snowflake.GenID(),
			sharedSecret: snowflake.GenID(), sharedPlain: snowflake.GenID(), sharedHistory: snowflake.GenID(), sharedRecycled: snowflake.GenID(),
			linkTargetCluster: snowflake.GenID(), plainRole: snowflake.GenID(),
		}
		secretMenu, err := configButtonMenuTx(ctx, tx, tenantID, systemopenapi.ConfigSecretReadPermission, "下发加密配置")
		if err != nil {
			return err
		}
		if fx.namespaceMenu, err = configButtonMenuTx(ctx, tx, tenantID, configNamespaceManagePermission, "管理命名空间"); err != nil {
			return err
		}
		rows, err := fx.rows(ctx, plainUser, keeperUser, secretMenu)
		if err != nil {
			return err
		}
		if err := insertClientFixtures(ctx, tx, rows); err != nil {
			return err
		}
		if err := run(fx); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}

// configButtonMenuTx 返回租户里权限码为 authCode 的按钮；测试库没有初始化这个按钮时在测试事务里临时建一个。
func configButtonMenuTx(ctx context.Context, tx gdb.TX, tenantID, authCode, title string) (int64, error) {
	const buttonType = 3
	existing, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantID, Type: buttonType, AuthCode: authCode}).Value("id")
	if err != nil || existing.Int64() > 0 {
		return existing.Int64(), err
	}
	id := snowflake.GenID()
	_, err = dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{
		Id: id, TenantId: tenantID, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("ConfigButtonTest%d", id), Title: title,
		Type: buttonType, AuthCode: authCode, Status: 1,
	}).Insert()
	return id, err
}

func (fx configSecretScopeFixture) rows(ctx context.Context, plainUser, keeperUser, secretMenu int64) ([]clientFixtureRow, error) {
	tenantID := fx.tenantID
	secret, err := encryptConfigCenterValue(ctx, tenantID, "db.password", "s3cret-value")
	if err != nil {
		return nil, err
	}
	plainRole, keeperRole := fx.plainRole, snowflake.GenID()
	app, dev, prod, devCluster := snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
	sharedApp, sharedProd, sharedCluster := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
	code := fmt.Sprintf("secret-scope-%d", app)
	namespace := func(id, appID, clusterID int64, name string) clientFixtureRow {
		return clientFixtureRow{dao.ConfigNamespace.Table(), do.ConfigNamespace{Id: id, TenantId: tenantID, AppId: appID, ClusterId: clusterID, Name: name, Format: "properties", Status: 1}}
	}
	item := func(id, namespaceID int64, key, value string, secret bool) clientFixtureRow {
		return clientFixtureRow{dao.ConfigItem.Table(), do.ConfigItem{Id: id, TenantId: tenantID, NamespaceId: namespaceID, Key: key, Value: value, ValueType: "string", IsSecret: secret, Status: 1}}
	}
	recycled := item(snowflake.GenID(), fx.sharedRecycled, "db.password", secret, true)
	recycledItem := recycled.data.(do.ConfigItem)
	recycledItem.DeletedAt = gtime.Now()
	recycled.data = recycledItem
	return []clientFixtureRow{
		{dao.AdminUser.Table(), do.AdminUser{Id: plainUser, TenantId: tenantID, Username: code + "-plain", Password: "unusable", Status: 1}},
		{dao.AdminUser.Table(), do.AdminUser{Id: keeperUser, TenantId: tenantID, Username: code + "-keeper", Password: "unusable", Status: 1}},
		{dao.AdminRole.Table(), do.AdminRole{Id: plainRole, TenantId: tenantID, Name: "config editor", Code: code + "-plain", Status: 1, FieldPermissions: gjson.New([]string{"*"})}},
		{dao.AdminRole.Table(), do.AdminRole{Id: keeperRole, TenantId: tenantID, Name: "config secret keeper", Code: code + "-keeper", Status: 1, FieldPermissions: gjson.New([]string{"*"})}},
		{dao.AdminUserRole.Table(), do.AdminUserRole{Id: snowflake.GenID(), TenantId: tenantID, UserId: plainUser, RoleId: plainRole}},
		{dao.AdminUserRole.Table(), do.AdminUserRole{Id: snowflake.GenID(), TenantId: tenantID, UserId: keeperUser, RoleId: keeperRole}},
		{dao.AdminRoleMenu.Table(), do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: tenantID, RoleId: keeperRole, MenuId: secretMenu}},
		{dao.AdminRoleMenu.Table(), do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: tenantID, RoleId: plainRole, MenuId: fx.namespaceMenu}},
		{dao.AdminRoleMenu.Table(), do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: tenantID, RoleId: keeperRole, MenuId: fx.namespaceMenu}},

		{dao.ConfigApp.Table(), do.ConfigApp{Id: app, TenantId: tenantID, AppId: code, Name: code, Status: 1}},
		{dao.ConfigEnvironment.Table(), do.ConfigEnvironment{Id: dev, TenantId: tenantID, AppId: app, Code: "DEV", Name: "dev", Status: 1}},
		{dao.ConfigEnvironment.Table(), do.ConfigEnvironment{Id: prod, TenantId: tenantID, AppId: app, Code: "PROD", Name: "prod", Status: 1}},
		{dao.ConfigCluster.Table(), do.ConfigCluster{Id: devCluster, TenantId: tenantID, EnvironmentId: dev, Code: "default", Name: "default", Status: 1}},
		{dao.ConfigCluster.Table(), do.ConfigCluster{Id: fx.targetCluster, TenantId: tenantID, EnvironmentId: prod, Code: "default", Name: "default", Status: 1}},
		namespace(fx.sourceNamespace, app, devCluster, "application"),
		item(fx.sourcePlainItem, fx.sourceNamespace, "timeout", "3000", false),
		item(fx.sourceSecretItem, fx.sourceNamespace, "db.password", secret, true),

		// 另一个应用的 PROD 命名空间，用来设为公开并关联到当前应用的 PROD 集群。
		{dao.ConfigApp.Table(), do.ConfigApp{Id: sharedApp, TenantId: tenantID, AppId: code + "-shared", Name: code + "-shared", Status: 1}},
		{dao.ConfigEnvironment.Table(), do.ConfigEnvironment{Id: sharedProd, TenantId: tenantID, AppId: sharedApp, Code: "PROD", Name: "prod", Status: 1}},
		{dao.ConfigCluster.Table(), do.ConfigCluster{Id: sharedCluster, TenantId: tenantID, EnvironmentId: sharedProd, Code: "default", Name: "default", Status: 1}},
		namespace(fx.sharedSecret, sharedApp, sharedCluster, "common-secret"),
		item(snowflake.GenID(), fx.sharedSecret, "db.password", secret, true),
		namespace(fx.sharedPlain, sharedApp, sharedCluster, "common-plain"),
		item(snowflake.GenID(), fx.sharedPlain, "timeout", "3000", false),
		// 草稿已经没有加密配置，但历史发布里有，回滚就能重新发布出去。
		namespace(fx.sharedHistory, sharedApp, sharedCluster, "common-history"),
		{dao.ConfigRelease.Table(), do.ConfigRelease{Id: snowflake.GenID(), TenantId: tenantID, NamespaceId: fx.sharedHistory, ReleaseKey: code + "-history", Version: 1, Title: "history", Checksum: "history", Status: "published",
			Snapshot: gjson.New(configCenterSnapshot{"db.password": {Value: secret, ValueType: "string", Secret: true}})}},
		// 加密配置在回收站里，恢复后又回到草稿。
		namespace(fx.sharedRecycled, sharedApp, sharedCluster, "common-recycled"),
		recycled,
	}, nil
}

func isConfigPermissionDenied(err error) bool {
	return err != nil && gerror.Code(err).Code() == consts.CodeNoPermission
}

// 同步到其他环境会把加密配置的密文搬过去，那个环境的 Token 就能读到明文；没有“下发加密配置”不能同步加密配置。
func TestItemSyncRequiresSecretReadForEncryptedItemsPostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		syncInput := func(itemIDs ...int64) model.ConfigCenterItemSyncInput {
			return model.ConfigCenterItemSyncInput{SourceNamespaceId: fx.sourceNamespace, TargetClusterIds: []int64{fx.targetCluster}, ItemIds: itemIDs, Strategy: "cover"}
		}
		targetSecrets := func() (int, error) {
			return dao.ConfigItem.Ctx(fx.plain).TX(fx.tx).As("i").
				InnerJoin("config_namespace n", "n.id=i.namespace_id AND n.tenant_id=i.tenant_id AND n.deleted_at IS NULL").
				Where("i.tenant_id", fx.tenantID).Where("n.cluster_id", fx.targetCluster).Where("i.is_secret", true).Count()
		}

		if _, err := New().ItemSync(fx.plain, syncInput()); !isConfigPermissionDenied(err) {
			return fmt.Errorf("syncing all items including an encrypted one without secret:read must be denied, got %v", err)
		}
		if _, err := New().ItemSync(fx.plain, syncInput(fx.sourceSecretItem)); !isConfigPermissionDenied(err) {
			return fmt.Errorf("syncing a selected encrypted item without secret:read must be denied, got %v", err)
		}
		if count, err := targetSecrets(); err != nil || count != 0 {
			return fmt.Errorf("denied sync wrote %d encrypted items to the target (err=%v)", count, err)
		}
		if _, err := New().ItemSync(fx.plain, syncInput(fx.sourcePlainItem)); err != nil {
			return fmt.Errorf("syncing plain items must not require secret:read: %w", err)
		}
		if _, err := New().ItemSync(fx.keeper, syncInput()); err != nil {
			return fmt.Errorf("an operator with secret:read must be able to sync encrypted items: %w", err)
		}
		if count, err := targetSecrets(); err != nil || count != 1 {
			return fmt.Errorf("authorized sync copied %d encrypted items, want 1 (err=%v)", count, err)
		}
		return nil
	})
}

// 目标环境没有同名命名空间时同步会新建它：和手动新建一样要有「管理命名空间」，也不能和目标集群里已关联的共享命名空间重名。
func TestItemSyncCreatingTheTargetNamespaceFollowsTheNamespaceRulesPostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		syncPlain := func(ctx context.Context) error {
			_, err := New().ItemSync(ctx, model.ConfigCenterItemSyncInput{SourceNamespaceId: fx.sourceNamespace, TargetClusterIds: []int64{fx.targetCluster}, ItemIds: []int64{fx.sourcePlainItem}, Strategy: "cover"})
			return err
		}
		errorKey := func(err error) string {
			message, _ := inputerror.Message(err)
			return message.Key
		}
		if _, err := dao.AdminRoleMenu.Ctx(fx.plain).TX(fx.tx).Where(do.AdminRoleMenu{TenantId: fx.tenantID, RoleId: fx.plainRole, MenuId: fx.namespaceMenu}).Delete(); err != nil {
			return err
		}
		if err := syncPlain(fx.plain); errorKey(err) != "config_center.sync_namespace_create_forbidden" {
			return fmt.Errorf("syncing into a missing namespace without namespace:manage must be denied, got %v", err)
		}
		if _, err := dao.ConfigNamespaceLink.Ctx(fx.keeper).TX(fx.tx).Data(do.ConfigNamespaceLink{
			Id: snowflake.GenID(), TenantId: fx.tenantID, TargetClusterId: fx.targetCluster, SourceNamespaceId: fx.sharedPlain, NamespaceName: "application", Status: 1,
		}).Insert(); err != nil {
			return err
		}
		if err := syncPlain(fx.keeper); errorKey(err) != "config_center.shared_namespace_name_exists" {
			return fmt.Errorf("syncing must not create a namespace named like a linked shared namespace, got %v", err)
		}
		created, err := dao.ConfigNamespace.Ctx(fx.keeper).TX(fx.tx).Where(do.ConfigNamespace{TenantId: fx.tenantID, ClusterId: fx.targetCluster, Name: "application"}).Count()
		if err != nil || created != 0 {
			return fmt.Errorf("denied syncs created %d target namespaces (err=%v)", created, err)
		}
		return nil
	})
}

// 公开含加密配置的命名空间后，任何关联它的应用的 Token 都能读到明文；没有“下发加密配置”不能公开。
func TestNamespacePublishRequiresSecretReadWhenNamespaceHoldsSecretsPostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		clusterOf := func(id int64) (int64, error) {
			value, err := dao.ConfigNamespace.Ctx(fx.plain).TX(fx.tx).Where(do.ConfigNamespace{TenantId: fx.tenantID, Id: id}).Value("cluster_id")
			return value.Int64(), err
		}
		save := func(ctx context.Context, id int64, name string, public bool, remark string) error {
			cluster, err := clusterOf(id)
			if err != nil {
				return err
			}
			_, err = New().NamespaceUpdate(ctx, model.ConfigCenterNamespaceUpdateInput{Id: id, ConfigCenterNamespaceCreateInput: model.ConfigCenterNamespaceCreateInput{ClusterId: cluster, Name: name, Format: "properties", IsPublic: public, Status: 1, Remark: remark}})
			return err
		}
		for _, namespace := range []struct {
			id   int64
			name string
		}{{fx.sharedSecret, "common-secret"}, {fx.sharedHistory, "common-history"}, {fx.sharedRecycled, "common-recycled"}} {
			if err := save(fx.plain, namespace.id, namespace.name, true, ""); !isConfigPermissionDenied(err) {
				return fmt.Errorf("publishing %s without secret:read must be denied, got %v", namespace.name, err)
			}
		}
		if err := save(fx.plain, fx.sharedPlain, "common-plain", true, ""); err != nil {
			return fmt.Errorf("publishing a namespace without encrypted items must not require secret:read: %w", err)
		}
		if err := save(fx.keeper, fx.sharedSecret, "common-secret", true, ""); err != nil {
			return fmt.Errorf("an operator with secret:read must be able to publish encrypted items: %w", err)
		}
		// 已经公开的命名空间只改备注或取消公开，不再要求该权限。
		if err := save(fx.plain, fx.sharedSecret, "common-secret", true, "remark"); err != nil {
			return fmt.Errorf("editing an already public namespace must not require secret:read: %w", err)
		}
		if err := save(fx.plain, fx.sharedSecret, "common-secret", false, "remark"); err != nil {
			return fmt.Errorf("withdrawing a public namespace must not require secret:read: %w", err)
		}
		return nil
	})
}

// 关联含加密配置的公开命名空间，等于把明文交给目标应用的 Token；没有“下发加密配置”不能建立或重新启用这种关联。
func TestNamespaceLinkRequiresSecretReadWhenSourceHoldsSecretsPostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		if _, err := fx.tx.Model(dao.ConfigNamespace.Table()).Ctx(fx.plain).Where(do.ConfigNamespace{TenantId: fx.tenantID}).WhereIn("id", []int64{fx.sharedSecret, fx.sharedPlain}).Data(do.ConfigNamespace{IsPublic: true}).Update(); err != nil {
			return err
		}
		createLink := func(ctx context.Context, source int64, alias string, status int) (int64, error) {
			return New().NamespaceLinkCreate(ctx, model.ConfigCenterNamespaceLinkCreateInput{TargetClusterId: fx.targetCluster, SourceNamespaceId: source, NamespaceName: alias, Status: status})
		}
		updateLink := func(ctx context.Context, id, source int64, alias string, status int) (int64, error) {
			return New().NamespaceLinkUpdate(ctx, model.ConfigCenterNamespaceLinkUpdateInput{Id: id, ConfigCenterNamespaceLinkCreateInput: model.ConfigCenterNamespaceLinkCreateInput{TargetClusterId: fx.targetCluster, SourceNamespaceId: source, NamespaceName: alias, Status: status}})
		}
		if _, err := createLink(fx.plain, fx.sharedSecret, "common-secret", 1); !isConfigPermissionDenied(err) {
			return fmt.Errorf("linking a namespace with encrypted items without secret:read must be denied, got %v", err)
		}
		if _, err := createLink(fx.plain, fx.sharedPlain, "common-plain", 1); err != nil {
			return fmt.Errorf("linking a namespace without encrypted items must not require secret:read: %w", err)
		}
		linkID, err := createLink(fx.keeper, fx.sharedSecret, "common-secret", 1)
		if err != nil {
			return fmt.Errorf("an operator with secret:read must be able to link encrypted items: %w", err)
		}
		if _, err := updateLink(fx.plain, linkID, fx.sharedSecret, "common-secret", 2); err != nil {
			return fmt.Errorf("disabling a link must not require secret:read: %w", err)
		}
		if _, err := updateLink(fx.plain, linkID, fx.sharedSecret, "common-secret", 1); !isConfigPermissionDenied(err) {
			return fmt.Errorf("re-enabling a link to encrypted items without secret:read must be denied, got %v", err)
		}
		// 从回收站恢复关联与新建关联等价。
		restored := gdb.Record{
			"source_namespace_id": gvar.New(fx.sharedSecret), "target_cluster_id": gvar.New(fx.targetCluster),
			"namespace_name": gvar.New("restored-secret"), "status": gvar.New(1),
		}
		if err := prepareConfigRestorationTx(fx.plain, fx.tx, "config_namespace_link", restored); !isConfigPermissionDenied(err) {
			return fmt.Errorf("restoring a link to encrypted items without secret:read must be denied, got %v", err)
		}
		if err := prepareConfigRestorationTx(fx.keeper, fx.tx, "config_namespace_link", restored); err != nil {
			return fmt.Errorf("an operator with secret:read must be able to restore the link: %w", err)
		}
		return nil
	})
}

// 字段守卫在配置值只读时把请求改成“保留原密文”；只取消敏感标记不能借此把密文清空成明文空值。
func TestKeepingTheSecretCannotClearTheSensitiveFlagPostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		_, err := New().ItemUpdate(fx.keeper, model.ConfigCenterItemUpdateInput{Id: fx.sourceSecretItem, ConfigCenterItemCreateInput: model.ConfigCenterItemCreateInput{NamespaceId: fx.sourceNamespace, Key: "db.password", ValueType: "string", IsSecret: false, KeepSecret: true, Value: "", Status: 1}})
		if err == nil {
			return errors.New("turning a kept secret into a plain item succeeded")
		}
		stored, err := dao.ConfigItem.Ctx(fx.keeper).TX(fx.tx).Where(do.ConfigItem{TenantId: fx.tenantID, Id: fx.sourceSecretItem}).Fields("value,is_secret").One()
		if err != nil {
			return err
		}
		if !stored["is_secret"].Bool() || !envelope.IsEnvelope(stored["value"].String()) {
			return fmt.Errorf("the secret item changed to is_secret=%v, encrypted=%v", stored["is_secret"].Bool(), envelope.IsEnvelope(stored["value"].String()))
		}
		return nil
	})
}

// 编辑加密配置时不改值（前端不回显密文，或字段守卫把只读的值改成「保留原密文」）：只改备注等其他字段，原密文原样保留。
// 保留的前提是库里那一项确实是密文、类型和键名都没变：密文绑定键名，改了键名就解不开；原来不是密文的项不能借
// 「保留」把空值当成密文。被拒时库里的值不变。
func TestKeepingTheSecretPreservesTheCiphertextOnlyForTheSameKeyPostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		stored := func(id int64) (gdb.Record, error) {
			return dao.ConfigItem.Ctx(fx.keeper).TX(fx.tx).Where(do.ConfigItem{TenantId: fx.tenantID, Id: id}).Fields("key,value,value_type,is_secret,remark").One()
		}
		before, err := stored(fx.sourceSecretItem)
		if err != nil {
			return err
		}
		keep := func(id int64, key, valueType, remark string) error {
			_, err := New().ItemUpdate(fx.keeper, model.ConfigCenterItemUpdateInput{Id: id, ConfigCenterItemCreateInput: model.ConfigCenterItemCreateInput{NamespaceId: fx.sourceNamespace, Key: key, ValueType: valueType, IsSecret: true, KeepSecret: true, Value: "", Status: 1, Remark: remark}})
			return err
		}
		if err := keep(fx.sourceSecretItem, "db.password", "string", "只改备注"); err != nil {
			return fmt.Errorf("keeping the secret while editing the remark: %w", err)
		}
		after, err := stored(fx.sourceSecretItem)
		if err != nil {
			return err
		}
		if after["value"].String() != before["value"].String() || !after["is_secret"].Bool() || after["remark"].String() != "只改备注" {
			return fmt.Errorf("keeping the secret must only change the remark, got is_secret=%v remark=%q, ciphertext kept=%v",
				after["is_secret"].Bool(), after["remark"].String(), after["value"].String() == before["value"].String())
		}
		for _, tc := range []struct {
			name, key, valueType string
			id                   int64
			want                 string
		}{
			{"renamed key", "db.password.renamed", "string", fx.sourceSecretItem, "config_center.keep_secret_key_changed"},
			{"changed type", "db.password", "json", fx.sourceSecretItem, "config_center.keep_secret_type_changed"},
			{"plain item", "timeout", "string", fx.sourcePlainItem, "config_center.keep_secret_not_secret"},
		} {
			if err := bizfixture.ExpectClientError(keep(tc.id, tc.key, tc.valueType, "被拒"), tc.want); err != nil {
				return fmt.Errorf("%s: %w", tc.name, err)
			}
		}
		secret, err := stored(fx.sourceSecretItem)
		if err != nil {
			return err
		}
		if secret["key"].String() != after["key"].String() || secret["value"].String() != after["value"].String() || secret["remark"].String() != after["remark"].String() {
			return fmt.Errorf("a refused keep-secret save changed the secret item to key=%q remark=%q", secret["key"].String(), secret["remark"].String())
		}
		plain, err := stored(fx.sourcePlainItem)
		if err != nil || plain["is_secret"].Bool() || plain["value"].String() != "3000" {
			return fmt.Errorf("a refused keep-secret save changed the plain item to is_secret=%v value=%q (err=%v)", plain["is_secret"].Bool(), plain["value"].String(), err)
		}
		return nil
	})
}
