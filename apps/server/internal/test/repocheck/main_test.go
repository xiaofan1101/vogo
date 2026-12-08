// Package repocheck 检查不属于某一个包的仓库规则：初始化 SQL、配置文件、全仓源码约束，以及需要链接全部 service 才能核对的注册表。
package repocheck

import (
	"testing"

	"vogo/internal/test/pgtest"

	// 链接整个程序，各 service 在 init 里做的注册（例如字段守卫的数据范围检查）才会生效。
	_ "vogo/internal/cmd"
)

func TestMain(m *testing.M) { pgtest.Main(m) }
