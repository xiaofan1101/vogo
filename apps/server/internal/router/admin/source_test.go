package admin

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// readAdminSource 返回本包的全部非测试源码：先是入口 admin.go，再按文件名拼接各模块文件，
// 供检查后台中间件顺序和路由挂载方式的契约测试使用。
func readAdminSource() ([]byte, error) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool {
		if (files[i] == "admin.go") != (files[j] == "admin.go") {
			return files[i] == "admin.go"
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
