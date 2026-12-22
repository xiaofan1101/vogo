package router

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// readRouterSource 返回 router 包的全部非测试源码（不含子包 api、admin）：先是入口 routes.go，再按文件名拼接其余文件，
// 供检查全局中间件顺序的契约测试使用。
func readRouterSource() ([]byte, error) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool {
		if (files[i] == "routes.go") != (files[j] == "routes.go") {
			return files[i] == "routes.go"
		}
		return files[i] < files[j]
	})
	var source []byte
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		source = append(append(source, raw...), '\n')
	}
	return source, nil
}
