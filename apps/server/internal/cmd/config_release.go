//go:build vogo_release

package cmd

import (
	"context"
	"os"
	"path/filepath"

	"github.com/gogf/gf/v2/errors/gerror"
)

// LoadStartupConfig 在发布版中只从真实可执行文件同目录读取一次，不按工作目录搜索。
func LoadStartupConfig(ctx context.Context) error {
	executable, err := os.Executable()
	if err != nil {
		return gerror.New("无法定位 Server 配置文件")
	}
	return loadReleaseConfig(ctx, filepath.Join(filepath.Dir(executable), "config.yaml"))
}
