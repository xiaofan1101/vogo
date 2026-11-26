package cmd

import (
	_ "embed"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gmode"
)

const (
	openAPIPath = "/api.json"
	swaggerPath = "/swagger"
)

// Redoc 固定版本并用 SRI 校验脚本内容，CDN 上的文件被替换时浏览器拒绝执行。
// 来源：npm 包 redoc@2.5.4 的 bundles/redoc.standalone.js，经 jsDelivr 原样分发；
// 哈希取自 https://data.jsdelivr.com/v1/packages/npm/redoc@2.5.4?structure=flat 中该文件的 sha256（base64，2026-11-25 查询）。
// 升级时版本和哈希一起改。
const (
	redocScriptURL       = "https://cdn.jsdelivr.net/npm/redoc@2.5.4/bundles/redoc.standalone.js"
	redocScriptIntegrity = "sha256-3K92YSvEo/vMkjqJZt7i9hRqXzLlzhtvAt1gy7+JUAs="
)

//go:embed admin-openapi.json
var runtimeOpenAPISpec []byte

const apiReferenceHTML = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Vogo API Reference</title>
</head>
<body>
  <redoc spec-url="/api.json"></redoc>
  <script src="` + redocScriptURL + `" integrity="` + redocScriptIntegrity + `" crossorigin="anonymous"></script>
</body>
</html>`

// bindAPIReference 只在非生产模式提供接口文档：生产环境不对匿名请求公开完整的接口清单。
func bindAPIReference(server *ghttp.Server) {
	bindAPIReferenceForMode(server, gmode.Mode())
}

func bindAPIReferenceForMode(server *ghttp.Server, mode string) {
	if isProductionMode(mode) {
		return
	}
	server.BindHandler(openAPIPath, serveRuntimeOpenAPI)
	server.BindHandler(swaggerPath, serveRuntimeAPIReference)
}

// isProductionMode 与启动安全校验（utility.ValidateStartupSecurity 拒绝默认 JWT 密钥）使用同一生产模式判断。
func isProductionMode(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case gmode.PRODUCT, "production":
		return true
	default:
		return false
	}
}

func serveRuntimeOpenAPI(request *ghttp.Request) {
	request.Response.Header().Set("Content-Type", "application/json; charset=utf-8")
	request.Response.Header().Set("Cache-Control", "no-cache")
	request.Response.Write(runtimeOpenAPISpec)
}

func serveRuntimeAPIReference(request *ghttp.Request) {
	request.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	request.Response.Header().Set("Cache-Control", "no-cache")
	request.Response.Write(apiReferenceHTML)
}
