//go:build !vogo_release

package cmd

import (
	"context"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
)

// LoadStartupConfig 让本地启动器继续通过 GoFrame 指定开发配置目录。
func LoadStartupConfig(ctx context.Context) error {
	data, err := g.Cfg().Data(ctx)
	if err != nil {
		return gerror.New("读取 Server 开发配置失败")
	}
	return applyStartupConfig(ctx, data, false)
}
