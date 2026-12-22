package observability

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"
	"go.opentelemetry.io/otel/attribute"
)

// ghttpServerInstrument 是 GoFrame HTTP Server 指标的 instrument 名（ghttp 包内未导出的 instrumentName）。
// 升级 GoFrame 后若改名，metrics_test.go 的序列数测试会失败。
const ghttpServerInstrument = "github.com/gogf/gf/v2/net/ghttp.Server"

const (
	attrServerAddress = attribute.Key("server.address")
	attrHTTPRoute     = attribute.Key("http.route")
	attrHTTPMethod    = attribute.Key("http.request.method")

	// routeStatic 是静态文件（前端构建产物）请求的 http.route。
	routeStatic = "static"
	// routeUnmatched 是没有匹配路由的请求的 http.route：前端页面回退、接口 404、缺失的静态资源。
	routeUnmatched = "unmatched"
	// methodOther 是非标准请求方法的 http.request.method，与 OpenTelemetry 语义约定一致。
	methodOther = "_OTHER"
)

var standardMethods = map[string]bool{
	"GET": true, "HEAD": true, "POST": true, "PUT": true, "PATCH": true,
	"DELETE": true, "OPTIONS": true, "CONNECT": true, "TRACE": true,
}

// labelNormalizer 在记录前改写标签，ctx 是记录时的请求上下文。
type labelNormalizer func(ctx context.Context, attrs []attribute.KeyValue) []attribute.KeyValue

func labelNormalizerFor(instrument string) labelNormalizer {
	if instrument == ghttpServerInstrument {
		return normalizeServerLabels
	}
	return nil
}

// normalizeServerLabels 让 HTTP Server 指标的标签取值有限：
//   - http.route：GoFrame 对没有匹配路由的请求写原始路径，改成 static 或 unmatched；
//   - http.request.method：任意方法名都能发到 Server，非标准方法改成 _OTHER；
//   - server.address：取自请求头 Host，客户端可以随意填写，去掉。
func normalizeServerLabels(ctx context.Context, attrs []attribute.KeyValue) []attribute.KeyValue {
	result := make([]attribute.KeyValue, 0, len(attrs))
	for _, kv := range attrs {
		switch kv.Key {
		case attrServerAddress:
			continue
		case attrHTTPRoute:
			kv = attrHTTPRoute.String(routeLabel(ctx))
		case attrHTTPMethod:
			if !standardMethods[kv.Value.AsString()] {
				kv = attrHTTPMethod.String(methodOther)
			}
		}
		result = append(result, kv)
	}
	return result
}

// routeLabel 返回注册路由的模式串（如 /api/v1/member/profile），静态文件和没有匹配路由的请求返回固定值；
// 没有请求上下文时按未匹配处理。
func routeLabel(ctx context.Context) string {
	request := ghttp.RequestFromCtx(ctx)
	if request == nil {
		return routeUnmatched
	}
	if handler := request.GetServeHandler(); handler != nil && handler.Handler != nil && handler.Handler.Router != nil {
		return handler.Handler.Router.Uri
	}
	if request.StaticFile != nil {
		return routeStatic
	}
	return routeUnmatched
}
