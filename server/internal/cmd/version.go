package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/gogf/gf/v2/os/gcmd"

	"vogo/internal/library/buildinfo"
)

// NewVersionCommand 返回 vogo-server version：只打印构建注入的版本信息，不读配置、不连数据库。
func NewVersionCommand() *gcmd.Command {
	return &gcmd.Command{
		Name:  "version",
		Usage: "version",
		Brief: "打印版本号、提交和构建时间",
		Func: func(ctx context.Context, parser *gcmd.Parser) error {
			_, err := fmt.Fprintln(os.Stdout, "vogo-server "+buildinfo.Summary())
			return err
		},
	}
}
