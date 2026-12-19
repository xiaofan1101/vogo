// Package pgtest contains PostgreSQL integration-test helpers.
package pgtest

import (
	"errors"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/database/gdb"
)

const (
	RunDBTestsEnv          = "VOGO_RUN_DB_TESTS"
	PostgresDSNEnv         = "VOGO_PG_INTEGRATION_DSN"
	PartitionCleanupDSNEnv = "VOGO_PG_PARTITION_CLEANUP_DSN"
)

var errInvalidPostgresDSN = errors.New("invalid PostgreSQL integration DSN")
var disposableDatabase = regexp.MustCompile(`^vogo_deleted_test_[a-zA-Z0-9_]+$`)
var cleanupOptions = regexp.MustCompile(`^sslmode=(disable|require|verify-ca|verify-full)$`)

// 仅测试父进程清理自己建的分区时使用。限制到同一个一次性库，不允许通过连接选项覆盖目标。
func partitionCleanupNode(appDSN, ownerDSN string) (gdb.ConfigNode, error) {
	app, err := parsePostgresURL(appDSN)
	if err != nil {
		return gdb.ConfigNode{}, err
	}
	owner, err := parsePostgresURL(ownerDSN)
	if err != nil || app.Host != owner.Host || app.Port != owner.Port || app.Name != owner.Name ||
		!disposableDatabase.MatchString(owner.Name) {
		return gdb.ConfigNode{}, errInvalidPostgresDSN
	}
	// GoFrame 驱动会把解码后的选项拼进连接串，两个连接都只接受单个明确的 SSL 模式。
	for _, node := range []gdb.ConfigNode{app, owner} {
		if node.Extra != "" && !cleanupOptions.MatchString(node.Extra) {
			return gdb.ConfigNode{}, errInvalidPostgresDSN
		}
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
	return installGoFrameDefault(rawDSN)
}

func installGoFrameDefault(rawDSN string) (restore func() error, err error) {
	node, err := parsePostgresURL(rawDSN)
	if err != nil {
		return nil, err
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
	parsed, err := url.Parse(strings.TrimSpace(rawDSN))
	if err != nil || parsed.Opaque != "" || parsed.Fragment != "" {
		return gdb.ConfigNode{}, errInvalidPostgresDSN
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "postgres" && scheme != "postgresql" {
		return gdb.ConfigNode{}, errInvalidPostgresDSN
	}
	if parsed.User == nil || parsed.User.Username() == "" || parsed.Hostname() == "" {
		return gdb.ConfigNode{}, errInvalidPostgresDSN
	}

	databaseName := strings.TrimPrefix(parsed.Path, "/")
	if databaseName == "" || strings.Contains(databaseName, "/") {
		return gdb.ConfigNode{}, errInvalidPostgresDSN
	}
	port := parsed.Port()
	if port == "" {
		port = "5432"
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return gdb.ConfigNode{}, errInvalidPostgresDSN
	}
	query, err := url.ParseQuery(parsed.RawQuery)
	if err != nil {
		return gdb.ConfigNode{}, errInvalidPostgresDSN
	}
	password, _ := parsed.User.Password()
	return gdb.ConfigNode{
		Type:  "pgsql",
		Host:  parsed.Hostname(),
		Port:  port,
		User:  parsed.User.Username(),
		Pass:  password,
		Name:  databaseName,
		Extra: query.Encode(),
	}, nil
}

func cloneConfig(config gdb.Config) gdb.Config {
	cloned := make(gdb.Config, len(config))
	for group, nodes := range config {
		cloned[group] = append(gdb.ConfigGroup(nil), nodes...)
	}
	return cloned
}
