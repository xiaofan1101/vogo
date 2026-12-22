package pgtest

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	_ "github.com/gogf/gf/contrib/nosql/redis/v2"
	"github.com/gogf/gf/v2/database/gredis"

	"vogo/internal/library/resourceguard"
	"vogo/internal/library/sqlobserve"
	"vogo/internal/test/sqlrecord"
)

const RedisAddressEnv = "VOGO_REDIS_INTEGRATION_ADDR"

// Main binds every participating test package to the explicitly supplied test
// database. Splitting service packages must not fall back to a developer DSN.
// 能连 PostgreSQL 的测试包都要在 TestMain 里调用它（见 main_contract_test.go）：先把配置文件里的数据库换成
// 连不上的地址，开启数据库测试时再把 default 换成 VOGO_PG_INTEGRATION_DSN 指定的测试库。
func Main(m *testing.M) {
	if err := blockConfiguredDatabases(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	restoreRedis, err := configureRedisFromEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	restore, err := ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "configure PostgreSQL integration database: %v\n", err)
		os.Exit(1)
	}
	// 写备份前的磁盘剩余检查（不少于总量的 10% 和 5 GB）按本机磁盘算：开发机磁盘快满时，备份、导出、恢复的测试
	// 和接口巡检都会失败，和代码无关。连库测试一律关掉这道检查；测剩余不足的测试自己把下限调高。
	resourceguard.DiskMinFreeRatio, resourceguard.DiskMinFreeBytes = 0, 0
	flushRecord := startSQLRecord()
	code := m.Run()
	if err = flushRecord(); err != nil {
		fmt.Fprintf(os.Stderr, "write SQL record: %v\n", err)
		code = 1
	}
	// 只是收拾测试库，不算测试结果：有的测试在子进程里故意把数据库换成连不上的地址，那时这里连不上库。
	if os.Getenv(RunDBTestsEnv) == "1" {
		if err = dropOrphanTenantPartitions(context.Background()); err != nil {
			fmt.Fprintf(os.Stderr, "warning: drop orphan tenant partitions: %v\n", err)
		}
	}
	restoreRedis()
	if err = restore(); err != nil {
		fmt.Fprintf(os.Stderr, "restore PostgreSQL integration database configuration: %v\n", err)
		code = 1
	}
	os.Exit(code)
}

// startSQLRecord 在设置了 sqlrecord.DirEnv 时采集这个测试进程发出的全部 SQL（SQL 大数据量性能测试用），
// 返回的函数把结果写进那个目录。
func startSQLRecord() func() error {
	dir := strings.TrimSpace(os.Getenv(sqlrecord.DirEnv))
	if dir == "" {
		return func() error { return nil }
	}
	recorder := sqlrecord.NewRecorder(dir)
	remove := sqlobserve.Add(recorder.Observe)
	return func() error {
		remove()
		return recorder.Flush()
	}
}

func configureRedisFromEnv() (func(), error) {
	if os.Getenv(RunDBTestsEnv) != "1" {
		return func() {}, nil
	}
	address := strings.TrimSpace(os.Getenv(RedisAddressEnv))
	host, port, err := net.SplitHostPort(address)
	number, numberErr := strconv.Atoi(port)
	if err != nil || host == "" || numberErr != nil || number < 1 || number > 65535 {
		return nil, errors.New(RedisAddressEnv + " must name a dedicated Redis host:port for integration tests")
	}
	previous, exists := gredis.GetConfig()
	gredis.SetConfig(&gredis.Config{Address: address})
	return func() {
		if exists {
			gredis.SetConfig(previous)
		} else {
			gredis.RemoveConfig()
		}
	}, nil
}
