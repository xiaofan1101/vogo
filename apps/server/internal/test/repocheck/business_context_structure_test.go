package repocheck

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// httpTransportImports 是能拿到 HTTP 请求的包：ghttp 本身，以及转出 g.RequestFromCtx 的 g。
var httpTransportImports = map[string]bool{
	"github.com/gogf/gf/v2/net/ghttp": true,
	"github.com/gogf/gf/v2/frame/g":   true,
}

// 业务上下文 bizctx 供服务和后台任务读取身份，不能依赖 HTTP 传输层：它一旦引用 ghttp，所有服务都间接依赖 HTTP，
// 同一段业务代码在请求里和在定时任务里会从不同来源取身份。「只认 WithValues 写入的值」这一行为由 bizctx 包的测试检查。
func TestBusinessContextDoesNotImportHTTPTransport(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "library", "bizctx", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("list bizctx sources: %v", err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		for _, item := range parsed.Imports {
			path, err := strconv.Unquote(item.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in %s: %v", file, err)
			}
			if httpTransportImports[path] {
				t.Errorf("%s must not depend on HTTP transport %q", filepath.Base(file), path)
			}
		}
	}
}
