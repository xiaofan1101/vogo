package router

import (
	"os"
	"testing"
)

// readRouterSource 返回路由注册的源码（routes.go、server.go、frontend.go 依次拼接），供检查路由挂载方式的契约测试使用。
func readRouterSource() ([]byte, error) {
	var source []byte
	for _, name := range []string{"routes.go", "server.go", "frontend.go"} {
		raw, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		source = append(append(source, raw...), '\n')
	}
	return source, nil
}

// readRepositoryFile 读取仓库里的文件（路径相对本包目录），读不到时测试失败。
func readRepositoryFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
