package configcenter

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

// 配置项的值对操作人隐藏时，导入和跨环境同步若按“提交值与原值相同就放行”比较，猜中返回成功、猜错返回无权限，
// 就能逐个试出布尔、端口、环境名这类低熵配置值。隐藏字段一写入就必须拒绝，结果与猜测的值无关。
func TestConfigItemImportAndSyncDenyHiddenValuesWhateverTheGuessPostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		ctx := fx.plain
		roleIDs, err := dao.AdminUserRole.Ctx(ctx).TX(fx.tx).Where(do.AdminUserRole{TenantId: fx.tenantID, UserId: bizctx.UserID(ctx)}).Fields("role_id").Array()
		if err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(fx.tx).Where(do.AdminRole{TenantId: fx.tenantID}).WhereIn("id", roleIDs).
			Data(do.AdminRole{FieldPermissions: gjson.New([]string{"config-center:item.value:hidden"})}).Update(); err != nil {
			return err
		}
		failures := []string{}
		expectDenied := func(name string, err error) {
			if gerror.Code(err).Code() != consts.CodeNoPermission {
				failures = append(failures, fmt.Sprintf("%s: want field permission denied, got %v", name, err))
			}
		}

		// 源命名空间里 timeout 的值是 3000。
		for _, guess := range []string{"3000", "4000"} {
			_, err := ConfigCenter().ItemImport(ctx, fx.sourceNamespace, "cover", []model.ConfigCenterImportItem{{Key: "timeout", Value: guess, ValueType: "string"}})
			expectDenied("import guessing "+guess, err)
		}

		// 目标环境已有同名配置项，值分别与源相同和不同：同步不能因为两边相等就放行。
		appID, err := dao.ConfigNamespace.Ctx(ctx).TX(fx.tx).Where(do.ConfigNamespace{TenantId: fx.tenantID, Id: fx.sourceNamespace}).Value("app_id")
		if err != nil {
			return err
		}
		targetNamespace, targetItem := snowflake.GenID(), snowflake.GenID()
		if err := insertClientFixtures(ctx, fx.tx, []clientFixtureRow{
			{dao.ConfigNamespace.Table(), do.ConfigNamespace{Id: targetNamespace, TenantId: fx.tenantID, AppId: appID.Int64(), ClusterId: fx.targetCluster, Name: "application", Format: "properties", Status: 1}},
			{dao.ConfigItem.Table(), do.ConfigItem{Id: targetItem, TenantId: fx.tenantID, NamespaceId: targetNamespace, Key: "timeout", Value: "3000", ValueType: "string", Status: 1}},
		}); err != nil {
			return err
		}
		for _, targetValue := range []string{"3000", "1"} {
			if _, err := dao.ConfigItem.Ctx(ctx).TX(fx.tx).Where(do.ConfigItem{TenantId: fx.tenantID, Id: targetItem}).Data(do.ConfigItem{Value: targetValue}).Update(); err != nil {
				return err
			}
			_, err := ConfigCenter().ItemSync(ctx, model.ConfigCenterItemSyncInput{SourceNamespaceId: fx.sourceNamespace, TargetClusterIds: []int64{fx.targetCluster}, ItemIds: []int64{fx.sourcePlainItem}, Strategy: "cover"})
			expectDenied("sync onto target value "+targetValue, err)
		}
		if len(failures) > 0 {
			return fmt.Errorf("%s", strings.Join(failures, "; "))
		}
		return nil
	})
}
