package agentmanager

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 下载 Task Agent 安装包先按编号查出配置和它的运行环境（配置表起了别名 c，再连运行环境表）。条件写成表名时
// PostgreSQL 报 invalid reference to FROM-clause entry，只要配置存在，下载就是 500。查到配置后测试里没有安装包模板，
// 应该停在「安装包没准备好」这类给人看的错误上。
func TestConfigurationPackageFindsTheConfigurationThroughItsAliasPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		environmentID, configurationID := snowflake.GenID(), snowflake.GenID()
		if _, err := tx.Exec(`INSERT INTO shared.agent_runtime_environment (id,tenant_id,code,name,status)
			VALUES ($1,$2,$3,'package lookup','enabled')`, environmentID, consts.DefaultTenantId, fmt.Sprintf("pkg-lookup-%d", environmentID)); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO shared.agent_configuration
			(id,tenant_id,runtime_environment_id,agent_type,route_strategy,block_strategy,max_concurrency,settings,status,revision)
			VALUES ($1,$2,$3,'task','round_robin','serial',10,'{}'::jsonb,'enabled',1)`,
			configurationID, consts.DefaultTenantId, environmentID); err != nil {
			return err
		}

		_, err := New().ConfigurationPackage(ctx, agentmodel.ConfigurationPackageInput{ConfigurationId: configurationID, OS: "linux", Arch: "amd64"})

		if err == nil {
			t.Fatal("测试里没有安装包模板，下载应该报错")
		}
		if _, ok := inputerror.Message(err); !ok {
			t.Fatalf("查配置之后应该是给人看的业务错误，实际是：%v", err)
		}
		return nil
	})
}
