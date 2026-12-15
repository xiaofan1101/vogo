package configcenter

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/model"
	systemopenapi "vogo/internal/service/system/openapi"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 开放接口凭证绑定的配置应用已删除或停用时，读取配置要提示「配置应用不存在」，不能把数据库的「没有行」交给接口报 500。
func TestManagedClientReportsMissingConfigAppPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		access := model.OpenAPIAccess{
			TenantId: consts.DefaultTenantId, Code: systemopenapi.OpenAPIConfigRead, RegistrationId: snowflake.GenID(),
			OpenAPIScope: model.OpenAPIScope{ConfigAppId: snowflake.GenID(), ConfigEnvironmentId: snowflake.GenID()},
		}
		_, err := ConfigCenter().ManagedClient(systemopenapi.WithOpenAPIAccess(ctx, access))
		return bizfixture.ExpectClientError(err, "config_center.app_not_found")
	})
}
