package observability

import (
	"context"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// 导出前脱敏。GoFrame 在 span 里记录了完整请求头和响应头（Authorization、Cookie、Set-Cookie）、带查询参数的 URL、
// baggage、带参数的 SQL（db.statement）、连接串（db.link）、Redis 命令参数（会话令牌等）和 %+v 格式的错误详情
// （数据库错误里带 SQL 和参数）。按白名单只导出下列属性，其余一律丢弃；新增的埋点要导出新属性时在这里显式加入。

// spanAttributeAllowList 是允许导出的 span 属性（键名取自 GoFrame v2.10.4 源码）。
var spanAttributeAllowList = map[attribute.Key]bool{
	// gtrace.CommonLabels
	"hostname": true, "ip.intranet": true, "host.name": true,
	// gdb：不含 db.statement（带参数的 SQL）和 db.link（连接串）
	"db.type": true, "db.host": true, "db.port": true, "db.name": true, "db.user": true, "db.group": true,
	// contrib/nosql/redis
	"redis.address": true, "redis.db": true,
	// gclient 连接过程
	"http.address.remote": true, "http.address.local": true, "http.dns.start": true, "http.dns.done": true,
	"http.connect.start": true, "http.connect.done": true,
}

// eventAttributeAllowList 按事件名列出允许导出的事件属性；不在表里的事件只保留名字和时间。
var eventAttributeAllowList = map[string]map[attribute.Key]bool{
	// ghttp 服务端：只留 URL（改成只有路径），去掉 http.request.headers、http.request.baggage；
	// gclient 的同名事件只有请求头和 baggage，全部去掉。
	"http.request": {"http.request.url": true},
	// ghttp、gclient：只有 http.response.headers，全部去掉。
	"http.response": {},
	"db.execution": {
		"db.execution.cost": true, "db.execution.rows": true, "db.execution.txid": true, "db.execution.type": true,
	},
	// 去掉 redis.execution.arguments。
	"redis.execution": {"redis.execution.command": true, "redis.execution.cost": true},
}

// urlAttributes 是值为 URL 的属性，导出时只保留路径。
var urlAttributes = map[attribute.Key]bool{"http.request.url": true}

// redactingExporter 在交给下游导出器之前逐个替换成脱敏视图，不修改原 span。
type redactingExporter struct {
	next sdktrace.SpanExporter
}

func (e redactingExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	redacted := make([]sdktrace.ReadOnlySpan, len(spans))
	for i, span := range spans {
		redacted[i] = redactedSpan{ReadOnlySpan: span}
	}
	return e.next.ExportSpans(ctx, redacted)
}

func (e redactingExporter) Shutdown(ctx context.Context) error {
	return e.next.Shutdown(ctx)
}

// redactedSpan 覆盖会带出敏感内容的读取方法，其余方法沿用原 span。
type redactedSpan struct {
	sdktrace.ReadOnlySpan
}

// Name 去掉查询参数：gclient 的 span 名是完整的请求 URL。服务端 span 名是路由或请求路径，原样保留。
func (s redactedSpan) Name() string {
	return pathOnly(s.ReadOnlySpan.Name())
}

func (s redactedSpan) Attributes() []attribute.KeyValue {
	return allowedAttributes(s.ReadOnlySpan.Attributes(), spanAttributeAllowList)
}

func (s redactedSpan) Events() []sdktrace.Event {
	events := s.ReadOnlySpan.Events()
	result := make([]sdktrace.Event, len(events))
	for i, event := range events {
		result[i] = sdktrace.Event{
			Name:                  event.Name,
			Time:                  event.Time,
			Attributes:            allowedAttributes(event.Attributes, eventAttributeAllowList[event.Name]),
			DroppedAttributeCount: event.DroppedAttributeCount,
		}
	}
	return result
}

// Links 只保留关联的 span，去掉链接属性。
func (s redactedSpan) Links() []sdktrace.Link {
	links := s.ReadOnlySpan.Links()
	result := make([]sdktrace.Link, len(links))
	for i, link := range links {
		result[i] = sdktrace.Link{SpanContext: link.SpanContext}
	}
	return result
}

// Status 保留状态码（是否出错），去掉描述：GoFrame 用 %+v 写入错误，数据库错误里带完整 SQL 和参数。
func (s redactedSpan) Status() sdktrace.Status {
	return sdktrace.Status{Code: s.ReadOnlySpan.Status().Code}
}

func allowedAttributes(attrs []attribute.KeyValue, allowed map[attribute.Key]bool) []attribute.KeyValue {
	result := make([]attribute.KeyValue, 0, len(attrs))
	for _, kv := range attrs {
		if !allowed[kv.Key] {
			continue
		}
		if urlAttributes[kv.Key] {
			kv = kv.Key.String(pathOnly(kv.Value.AsString()))
		}
		result = append(result, kv)
	}
	return result
}

// pathOnly 去掉查询参数和片段；完整 URL（含协议）只保留路径，同时去掉其中的用户名密码和主机。
func pathOnly(raw string) string {
	if index := strings.IndexAny(raw, "?#"); index >= 0 {
		raw = raw[:index]
	}
	_, rest, isAbsolute := strings.Cut(raw, "://")
	if !isAbsolute {
		return raw
	}
	if index := strings.IndexByte(rest, '/'); index >= 0 {
		return rest[index:]
	}
	return "/"
}
