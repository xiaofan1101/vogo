package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/dbmigrate"
	"vogo/internal/env/runmode"
	sqlfiles "vogo/manifest/sql"
	"vogo/utility"
)

// migrateDatabaseGroup 是 migrate 使用的超级用户连接组；Server 运行时不用它。
const migrateDatabaseGroup = "admin"

// serverRoles 是初始化 SQL 创建的两个 Server 登录角色及对应的连接组，空库初始化时按连接组的密码设置。
var serverRoles = []struct {
	group string
	role  string
}{
	{group: gdb.DefaultGroupName, role: "vogo_app"},
	{group: "ddl", role: "vogo_ddl"},
}

// NewMigrateCommand 返回 vogo-server migrate 及其子命令 status、baseline。
func NewMigrateCommand() (*gcmd.Command, error) {
	migrate := &gcmd.Command{
		Name:  "migrate",
		Usage: "migrate [status|baseline]",
		Brief: "空库执行初始化 SQL 并设置 vogo_app、vogo_ddl 的密码；已初始化的库执行未执行的迁移（以 database.admin 连接）",
		Func: func(ctx context.Context, parser *gcmd.Parser) error {
			runner, err := newMigrateRunner()
			if err != nil {
				return err
			}
			roles, err := initialRolePasswords(gmode.Mode())
			if err != nil {
				return err
			}
			return runner.Up(ctx, roles)
		},
	}
	status := &gcmd.Command{
		Name:  "status",
		Brief: "查看数据库版本、程序版本和待执行的迁移，只读",
		Func: func(ctx context.Context, parser *gcmd.Parser) error {
			runner, err := newMigrateRunner()
			if err != nil {
				return err
			}
			return runner.Status(ctx)
		},
	}
	baseline := &gcmd.Command{
		Name:  "baseline",
		Brief: "给按当前初始化 SQL 建好但没有迁移记录的库记录版本，不执行任何 SQL",
		Func: func(ctx context.Context, parser *gcmd.Parser) error {
			runner, err := newMigrateRunner()
			if err != nil {
				return err
			}
			return runner.Baseline(ctx)
		},
	}
	if err := migrate.AddCommand(status, baseline); err != nil {
		return nil, err
	}
	return migrate, nil
}

func newMigrateRunner() (dbmigrate.Runner, error) {
	source, err := dbmigrate.Load(sqlfiles.Files)
	if err != nil {
		return dbmigrate.Runner{}, err
	}
	db, err := g.DB(migrateDatabaseGroup).Master()
	if err != nil {
		return dbmigrate.Runner{}, fmt.Errorf("连接 database.%s 失败: %w", migrateDatabaseGroup, err)
	}
	return dbmigrate.Runner{DB: db, Source: source, Out: os.Stdout}, nil
}

// initialRolePasswords 读取 Server 两个连接组的用户和密码。用户必须是初始化 SQL 创建的角色，
// 避免把密码设到其他角色（例如超级用户）上；生产模式拒绝空密码和仓库默认密码。
func initialRolePasswords(mode string) ([]dbmigrate.RolePassword, error) {
	roles := make([]dbmigrate.RolePassword, 0, len(serverRoles))
	for _, item := range serverRoles {
		// g.DB 首次取实例时 GoFrame 才把配置解析成 ConfigNode。
		g.DB(item.group)
		nodes, err := gdb.GetConfigGroup(item.group)
		if err != nil || len(nodes) == 0 {
			return nil, fmt.Errorf("读取 database.%s 配置失败", item.group)
		}
		if nodes[0].User != item.role {
			return nil, fmt.Errorf("database.%s.user 必须是初始化 SQL 创建的角色 %s", item.group, item.role)
		}
		roles = append(roles, dbmigrate.RolePassword{Role: item.role, Password: nodes[0].Pass})
	}
	if err := utility.ValidateConfiguredDatabasePasswords(mode); err != nil {
		return nil, err
	}
	return roles, nil
}

// verifyDatabaseVersion 核对数据库执行过的迁移与程序内置的一致。生产模式不一致时拒绝启动；
// 其他模式只告警，开发和测试库可以继续用 psql 直接执行初始化 SQL 建库。
func verifyDatabaseVersion(ctx context.Context, mode string) error {
	source, err := dbmigrate.Load(sqlfiles.Files)
	if err != nil {
		return err
	}
	db, err := g.DB().Master()
	if err == nil {
		err = dbmigrate.Verify(ctx, db, source)
	}
	if err == nil || runmode.IsProduct(mode) {
		return err
	}
	g.Log().Warningf(ctx, "数据库版本核对未通过，非生产模式继续启动: %s", err)
	return nil
}
