// Package pgtest contains PostgreSQL integration-test helpers.
package pgtest

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/test/pgtest/pgdsn"
)

const (
	RunDBTestsEnv          = "VOGO_RUN_DB_TESTS"
	PostgresDSNEnv         = "VOGO_PG_INTEGRATION_DSN"
	PartitionCleanupDSNEnv = "VOGO_PG_PARTITION_CLEANUP_DSN"
)

// 进程恢复演练仅在子进程的 GoFrame 连接中添加诊断名，不从 URL 接受额外选项。
const ProcessNameEnv = "VOGO_TEST_PROCESS_NAME"

var processName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,63}$`)

// 仅测试父进程清理自己建的分区时使用。限制到同一个一次性库，不允许通过连接选项覆盖目标。
func partitionCleanupNode(appDSN, ownerDSN string) (gdb.ConfigNode, error) {
	app, err := parsePostgresURL(appDSN)
	if err != nil {
		return gdb.ConfigNode{}, err
	}
	owner, err := parsePostgresURL(ownerDSN)
	if err != nil || app.Host != owner.Host || app.Port != owner.Port || app.Name != owner.Name {
		return gdb.ConfigNode{}, pgdsn.ErrInvalidTarget
	}
	return owner, nil
}

// ConfigureGoFrameDefaultFromEnv installs the integration DSN as GoFrame's
// default database for the current test process. It is a no-op unless the
// database integration-test switch is enabled.
func ConfigureGoFrameDefaultFromEnv() (restore func() error, err error) {
	if strings.TrimSpace(os.Getenv(RunDBTestsEnv)) != "1" {
		return func() error { return nil }, nil
	}
	rawDSN := strings.TrimSpace(os.Getenv(PostgresDSNEnv))
	if rawDSN == "" {
		return nil, errors.New(PostgresDSNEnv + " is required when " + RunDBTestsEnv + "=1")
	}
	node, err := parsePostgresURL(rawDSN)
	if err != nil {
		return nil, err
	}
	if owner := os.Getenv(PartitionCleanupDSNEnv); owner != "" {
		if _, err := partitionCleanupNode(rawDSN, owner); err != nil {
			return nil, err
		}
	}
	if err = checkIntegrationNode(context.Background(), node); err != nil {
		return nil, err
	}
	return installGoFrameDefault(rawDSN)
}

func installGoFrameDefault(rawDSN string) (restore func() error, err error) {
	node, err := parsePostgresURL(rawDSN)
	if err != nil {
		return nil, err
	}
	if name := os.Getenv(ProcessNameEnv); name != "" {
		if !processName.MatchString(name) {
			return nil, pgdsn.ErrInvalidTarget
		}
		node.Extra = strings.TrimPrefix(node.Extra+"&application_name="+name, "&")
	}
	previous := cloneConfig(gdb.GetAllConfig())
	if err = gdb.SetConfigGroup(gdb.DefaultGroupName, gdb.ConfigGroup{node}); err != nil {
		_ = gdb.SetConfig(previous)
		return nil, errors.New("configure GoFrame integration database failed")
	}

	var once sync.Once
	var restoreErr error
	return func() error {
		once.Do(func() {
			if err := gdb.SetConfig(previous); err != nil {
				restoreErr = errors.New("restore GoFrame database configuration failed")
			}
		})
		return restoreErr
	}, nil
}

func parsePostgresURL(rawDSN string) (gdb.ConfigNode, error) {
	parsed, err := pgdsn.Parse(rawDSN)
	if err != nil {
		return gdb.ConfigNode{}, err
	}
	port := parsed.Port()
	if port == "" {
		port = "5432"
	}
	password, _ := parsed.User.Password()
	return gdb.ConfigNode{
		Type:  "pgsql",
		Host:  parsed.Hostname(),
		Port:  port,
		User:  parsed.User.Username(),
		Pass:  password,
		Name:  strings.TrimPrefix(parsed.Path, "/"),
		Extra: parsed.RawQuery,
	}, nil
}

func cloneConfig(config gdb.Config) gdb.Config {
	cloned := make(gdb.Config, len(config))
	for group, nodes := range config {
		cloned[group] = append(gdb.ConfigGroup(nil), nodes...)
	}
	return cloned
}

// 与业务测试使用同一 PostgreSQL 驱动，不能只检查 URL 路径。
func checkIntegrationNode(ctx context.Context, node gdb.ConfigNode) error {
	db, err := gdb.New(node)
	if err != nil {
		return pgdsn.ErrInvalidTarget
	}
	defer db.Close(ctx)
	pool, err := db.Master()
	if err != nil {
		return pgdsn.ErrInvalidTarget
	}
	return pgdsn.Check(ctx, pool, node.Name, node.User, false)
}
