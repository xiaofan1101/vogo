// Package platformmenu 判断哪些菜单只属于平台租户：菜单结构、租户管理、开发工具、平台级系统任务等，
// 不能经套餐、角色授权、租户新建或恢复下发给租户。
package platformmenu

import "strings"

// authCodePrefixes 是平台专属权限码前缀；platform: 下的所有权限码都只属于平台租户。
var authCodePrefixes = []string{
	"tenant:", "dev:", "platform:", "server-center:",
	"system:menu:", "system:cron:", "system:storage-config:", "monitor:profiling:",
}

// paths 是平台专属页面；页面行本身没有权限码，按路由识别。
var paths = []string{"/tenant", "/dev", "/system/menu", "/system/cron", "/system/storage-config", "/monitor/profiling", "/server-center"}

// HasProtectedAuthCode 判断权限码是否属于平台专属前缀。
func HasProtectedAuthCode(authCode string) bool {
	for _, prefix := range authCodePrefixes {
		if strings.HasPrefix(authCode, prefix) {
			return true
		}
	}
	return false
}

// IsProtectedRow 判断单个菜单行本身是否平台专属（不看上级）。
func IsProtectedRow(authCode, path string) bool {
	if HasProtectedAuthCode(authCode) {
		return true
	}
	path = strings.TrimRight(path, "/")
	for _, protected := range paths {
		if path == protected || strings.HasPrefix(path, protected+"/") {
			return true
		}
	}
	return false
}

// tenantBaselineMenu 是所有非平台租户都有的租户基础菜单：套餐不能取消它，平台租户自己不显示。
type tenantBaselineMenu struct {
	path           string
	authCodePrefix string
}

// tenantBaselineMenus 列出租户基础菜单：
//   - 「我的套餐」：续费入口不能随套餐配置丢失；
//   - 「数据导出」：租户随时能导出自己的全部数据，不受套餐限制。
var tenantBaselineMenus = []tenantBaselineMenu{
	{path: "/system/subscription", authCodePrefix: "system:subscription:"},
	{path: "/system/data-export", authCodePrefix: "system:data-export:"},
}

// IsTenantBaselineRow 判断单个菜单行是否属于租户基础菜单（页面行按路由识别，按钮按权限码识别）。
func IsTenantBaselineRow(authCode, path string) bool {
	path = strings.TrimRight(path, "/")
	for _, menu := range tenantBaselineMenus {
		if strings.HasPrefix(authCode, menu.authCodePrefix) {
			return true
		}
		if path == menu.path || strings.HasPrefix(path, menu.path+"/") {
			return true
		}
	}
	return false
}

// TenantBaselineSet 返回租户基础菜单的 ID：菜单行本身是基础菜单，或它的任一上级是基础菜单。
func TenantBaselineSet(nodes []Node) map[int64]bool {
	byId := make(map[int64]Node, len(nodes))
	for _, node := range nodes {
		byId[node.Id] = node
	}
	result := make(map[int64]bool)
	for _, node := range nodes {
		current, depth := node, 0
		for depth <= len(nodes) {
			if IsTenantBaselineRow(current.AuthCode, current.Path) {
				result[node.Id] = true
				break
			}
			parent, ok := byId[current.Pid]
			if current.Pid == 0 || !ok {
				break
			}
			current, depth = parent, depth+1
		}
	}
	return result
}

// Node 是判断整棵子树时需要的菜单字段。
type Node struct {
	Id       int64
	Pid      int64
	AuthCode string
	Path     string
}

// ProtectedSet 返回平台专属的菜单 ID：菜单本身平台专属，或任一上级平台专属（例如平台页面下权限码不带平台前缀的按钮）。
func ProtectedSet(nodes []Node) map[int64]bool {
	byId := make(map[int64]Node, len(nodes))
	for _, node := range nodes {
		byId[node.Id] = node
	}
	protected := make(map[int64]bool, len(nodes))
	decided := make(map[int64]bool, len(nodes))
	var walk func(id int64, depth int) bool
	walk = func(id int64, depth int) bool {
		if decided[id] {
			return protected[id]
		}
		node, ok := byId[id]
		if !ok || depth > len(nodes) {
			return false
		}
		result := IsProtectedRow(node.AuthCode, node.Path) || (node.Pid != 0 && walk(node.Pid, depth+1))
		decided[id], protected[id] = true, result
		return result
	}
	for _, node := range nodes {
		walk(node.Id, 0)
	}
	return protected
}
