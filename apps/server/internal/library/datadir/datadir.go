// Package datadir 是服务落盘的统一位置：所有要写磁盘的东西都放在数据目录下，按用途分子目录。
//
// 数据目录固定，不能配置：生产模式是 /data/vogo，其他模式是服务运行目录下的 vogo/。只有日志可以在
// GoFrame 配置里用 logger.path 另外指定，没指定时放在数据目录的 logs/。目录不存在时由服务自己创建。
// 测试二进制里用一个临时目录，免得写进源码树。
package datadir

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/library/runmode"
)

// 数据目录下的子目录，按用途划分。
const (
	// Logs 是日志（logger.path 没有另外指定时）。
	Logs = "logs"
	// MasterKeys 是本地主密钥文件。
	MasterKeys = "master-keys"
	// Backups 是租户备份和租户数据导出。
	Backups = "backups"
	// Upload 是本地存储的附件（存储配置里本地存储的路径相对它）。
	Upload = "upload"
	// LogForward 是日志外发的运行状态（服务运行日志已发到的位置）。
	LogForward = "log-forward"
	// Tmp 是导出、打包等过程中的临时文件。
	Tmp = "tmp"
	// Diagnostics 是按需采集的性能剖析（pprof）文件和它们的说明，只是临时排查用，保留 7 天。
	Diagnostics = "diagnostics"
)

const (
	productRoot = "/data/vogo"
	developRoot = "vogo"
)

var (
	rootOnce sync.Once
	root     string
)

// Root 返回数据目录的绝对路径。
func Root() string {
	rootOnce.Do(func() {
		switch {
		case testing.Testing():
			dir, err := os.MkdirTemp("", "vogo-datadir-*")
			if err != nil {
				panic(fmt.Sprintf("create test data dir: %v", err))
			}
			root = dir
		case runmode.IsProduct(gmode.Mode()):
			root = productRoot
		default:
			if abs, err := filepath.Abs(developRoot); err == nil {
				root = abs
			} else {
				root = developRoot
			}
		}
	})
	return root
}

// UseRootForTest 让测试拉起的子进程沿用父进程的数据目录（父进程把 Root() 传给子进程）。只能在测试二进制里、
// 第一次用到数据目录之前调用。
func UseRootForTest(dir string) {
	if !testing.Testing() {
		panic("datadir.UseRootForTest is only for test binaries")
	}
	rootOnce.Do(func() { root = dir })
	if root != dir {
		panic("datadir root is already in use: " + root)
	}
}

// Path 返回数据目录下的路径（不创建）。
func Path(parts ...string) string {
	return filepath.Join(append([]string{Root()}, parts...)...)
}

// Ensure 返回数据目录下的目录路径，不存在时创建（权限 700：只有服务账号能读写）。
func Ensure(parts ...string) (string, error) {
	dir := Path(parts...)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create data directory %s: %w", dir, err)
	}
	return dir, nil
}

// Init 在启动时创建数据目录和各子目录；创建失败（例如 /data/vogo 不可写）时返回错误，服务不启动。
func Init() error {
	for _, sub := range []string{MasterKeys, Backups, Upload, LogForward, Tmp} {
		if _, err := Ensure(sub); err != nil {
			return err
		}
	}
	return nil
}
