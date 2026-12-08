// Package admin 是后台控制器的根包：各模块的控制器放在 controller/admin/<模块>，由 router/admin 直接引用；
// 这里只保留后台「代码生成」生成的模块用来登记路由的入口。
package admin

import "sync"

// GeneratedRoute 是代码生成的一个模块：路由前缀和它的控制器。
type GeneratedRoute struct {
	Prefix   string
	Handlers []any
}

var (
	generatedRoutesMu sync.RWMutex
	generatedRoutes   []GeneratedRoute
)

// RegisterGeneratedRoute 由生成的控制器在 init 里调用，登记自己的路由；router/admin 启动时按登记注册。
func RegisterGeneratedRoute(prefix string, handlers ...any) {
	generatedRoutesMu.Lock()
	defer generatedRoutesMu.Unlock()
	generatedRoutes = append(generatedRoutes, GeneratedRoute{Prefix: prefix, Handlers: handlers})
}

// GeneratedRoutes 返回已登记的生成模块的副本。
func GeneratedRoutes() []GeneratedRoute {
	generatedRoutesMu.RLock()
	defer generatedRoutesMu.RUnlock()
	result := make([]GeneratedRoute, len(generatedRoutes))
	copy(result, generatedRoutes)
	return result
}
