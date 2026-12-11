// Package buildinfo 是 Server 程序的版本、提交和构建时间（vogo-server version、启动日志和后台服务监控显示）。
//
// 发布构建用 gf build（make build ENV=<环境名>，见 scripts/vogo/vogo.sh）：版本来自 gf build -v，提交和构建时间由
// gf build 写入程序（构建时设 TZ=UTC，时间按 UTC 记）。go run、go build 编出的程序三项都是 dev。
package buildinfo

import (
	"strings"
	"time"

	"github.com/gogf/gf/v2/os/gbuild"
)

// 三个变量在启动时按 gf build 写入的信息设置一次，运行时不要赋值。
var (
	// Version 是发布版本，例如 v1.2.3，或 git describe 给出的 v1.2.3-4-gabc1234。
	Version = "dev"
	// Commit 是构建所用的提交哈希。
	Commit = "dev"
	// BuildTime 是构建时间（UTC，RFC 3339）。
	BuildTime = "dev"
)

func init() {
	info := gbuild.Info()
	Version, Commit, BuildTime = fromGFBuild(info.Version, info.Git, info.Time)
}

// fromGFBuild 把 gf build 写入的版本、「提交时间 提交哈希」和构建时间（TZ=UTC 下的 2006-01-02 15:04:05）换成三项版本信息；
// 缺的项是 dev。
func fromGFBuild(version, git, builtAt string) (string, string, string) {
	const unknown = "dev"
	resultVersion, resultCommit, resultTime := unknown, unknown, unknown
	if value := strings.TrimSpace(version); value != "" {
		resultVersion = value
	}
	if fields := strings.Fields(git); len(fields) > 0 {
		resultCommit = fields[len(fields)-1]
	}
	if parsed, err := time.ParseInLocation(time.DateTime, strings.TrimSpace(builtAt), time.UTC); err == nil {
		resultTime = parsed.Format(time.RFC3339)
	}
	return resultVersion, resultCommit, resultTime
}

// Summary 返回一行版本说明，供 version 子命令和启动日志使用。
func Summary() string {
	return "version=" + Version + " commit=" + Commit + " buildTime=" + BuildTime
}
