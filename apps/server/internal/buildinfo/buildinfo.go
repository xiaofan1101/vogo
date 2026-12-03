// Package buildinfo 保存构建时注入的版本信息。
//
// 发布构建用 -ldflags 注入（模块路径是 vogo，三项一起注入）：
//
//	go build -ldflags "-X vogo/internal/buildinfo.Version=v1.2.3 \
//	  -X vogo/internal/buildinfo.Commit=<提交哈希> \
//	  -X vogo/internal/buildinfo.BuildTime=<UTC 时间，RFC 3339>" .
//
// 注入点：deploy/Dockerfile、scripts/vogo/vogo.sh 的 Server 构建函数、.github/workflows/vogo-release.yml。
// 未注入（go run、普通开发构建）时三项都是 dev。
package buildinfo

// 三个变量只由 -ldflags -X 在构建时改写，运行时不要赋值。
var (
	// Version 是发布版本，例如 v1.2.3，或 git describe 给出的 v1.2.3-4-gabc1234。
	Version = "dev"
	// Commit 是构建所用的提交哈希。
	Commit = "dev"
	// BuildTime 是构建时间（UTC，RFC 3339）。
	BuildTime = "dev"
)

// Summary 返回一行版本说明，供 version 子命令和启动日志使用。
func Summary() string {
	return "version=" + Version + " commit=" + Commit + " buildTime=" + BuildTime
}
