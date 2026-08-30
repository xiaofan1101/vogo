package cmd

import (
	_ "embed"

	"github.com/gogf/gf/v2/net/ghttp"
)

const (
	openAPIPath = "/api.json"
	swaggerPath = "/swagger"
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
  <script src="https://cdn.redoc.ly/redoc/latest/bundles/redoc.standalone.js"></script>
</body>
</html>`

func bindAPIReference(server *ghttp.Server) {
	server.BindHandler(openAPIPath, serveRuntimeOpenAPI)
	server.BindHandler(swaggerPath, serveRuntimeAPIReference)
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
