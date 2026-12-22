package apisweep

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"vogo/internal/library/recyclecatalog"
	systemconfig "vogo/internal/service/system/config"
)

// 菜单、字典类型、回收站、定时任务的用例。

// sysCronFailed、sysCronUnknown 是执行日志的状态：确认只对结果未知的执行，重试只对失败的执行。
const (
	sysCronFailed  = 2
	sysCronUnknown = 5
)

// sysMenuDirectory 是菜单类型「目录」：目录不挂页面组件，也不能设外链、内嵌页面。
const sysMenuDirectory = 1

// sysDictResource 是回收站里字典类型的资源名：恢复、永久删除都对巡检自己建了又删掉的字典做。
const sysDictResource = "system:dict-type"

// sysMenuFields 是菜单编辑接口接受的字段：编辑时从菜单管理树里原样取回再提交（不改数据）。
var sysMenuFields = []string{"id", "pid", "name", "title", "path", "component", "icon", "type", "authCode", "redirect",
	"hideInMenu", "affixTab", "keepAlive", "link", "iframeSrc", "status", "remark"}

func systemCatalogCases() map[string]caseFunc {
	return map[string]caseFunc{
		"GET /admin/oper-log/list": func(c *caseCtx, req *request) {
			if c.variant == variantFull {
				modules := c.mustCall("GET /admin/oper-log/modules", c.env().tenant, request{})
				req.query["module"] = firstItem(modules, "items")["value"]
			}
		},
		// 只回填准备阶段设好的平台会员登录站点。配置页的分组、只读项和密文不能直接用作保存参数。
		"POST /admin/config/settings": func(c *caseCtx, req *request) {
			if c.variant == variantRoundTrip {
				sysAsPlatform(c, req)
				settings := c.mustCall("GET /admin/config/settings", c.env().platform, request{})
				const key = systemconfig.MemberLoginOriginKey
				row := sysFindRow(settings["items"], "key", key)
				if row["value"] != memberSiteOrigin {
					c.s.t.Fatal("未读取到巡检配置的会员登录站点")
				}
				req.body = map[string]any{"values": map[string]any{key: row["value"]}}
			}
		},
		"POST /admin/menu/create":      sysEditMenuCase,
		"POST /admin/menu/update":      sysEditMenuCase,
		"POST /admin/menu/sort":        sysSortMenuCase,
		"POST /admin/dept/sort":        sysSortDeptCase,
		"POST /admin/member/menu/sort": sysSortMemberMenuCase,
		"POST /admin/dict-type/create": writeSystemDicttypeCase,
		"POST /admin/dict-type/update": writeSystemDicttypeCase,
		"POST /admin/dict-data/create": func(c *caseCtx, req *request) {
			_, code := sysCreateDict(c, c.env().tenant)
			req.body = map[string]any{"dictType": code, "label": "巡检字典值", "value": sysUnique("sweep"), "status": sysStatusEnabled}
		},
		"POST /admin/dict-type/status": func(c *caseCtx, req *request) {
			id, _ := sysCreateDict(c, c.env().tenant)
			req.body = map[string]any{"ids": []any{id}, "status": sysStatusDisabled}
		},
		"POST /admin/dict-type/export": func(c *caseCtx, req *request) {
			id, _ := sysCreateDict(c, c.env().tenant)
			req.body = map[string]any{"ids": []any{id}}
		},
		"POST /admin/dict-type/delete": func(c *caseCtx, req *request) {
			id, _ := sysCreateDict(c, c.env().tenant)
			req.body = map[string]any{"ids": []any{id}}
		},
		// 导入文件的格式就是导出的格式：按编码识别字典，带一个字典项。
		"POST /admin/dict-type/import": func(c *caseCtx, req *request) {
			req.body = map[string]any{"dictionaries": []any{map[string]any{"type": sysUnique("apisweep_import"), "name": "接口巡检导入",
				"status": sysStatusEnabled, "items": []any{map[string]any{"label": "是", "value": "1", "status": sysStatusEnabled}}}}}
		},
		"GET /admin/reference/options": func(c *caseCtx, req *request) {
			req.query = map[string]any{"table": "admin_dept", "pid": "0"}

		},
		"GET /admin/deleted-data/list": sysDeletedListCase,
		"POST /admin/deleted-data/preview": func(c *caseCtx, req *request) {
			sysAsPlatform(c, req)
			req.body = map[string]any{"resource": sysDictResource, "ids": []any{sysDeletedDict(c)}, "action": "restore"}
		},
		"POST /admin/deleted-data/restore": func(c *caseCtx, req *request) {
			sysAsPlatform(c, req)
			req.body = map[string]any{"resource": sysDictResource, "ids": []any{sysDeletedDict(c)}}
		},
		"POST /admin/deleted-data/purge": func(c *caseCtx, req *request) {
			sysAsPlatform(c, req)
			req.body = map[string]any{"resource": sysDictResource, "ids": []any{sysDeletedDict(c)}}
		},
		"POST /admin/cron/run":         sysCronRunCase,
		"POST /admin/cron/log/confirm": sysCronConfirmCase,
		"POST /admin/cron/log/retry":   sysCronRetryCase,
	}
}

// sysEditMenuCase：编辑把菜单管理树里的第一个菜单原样存回；新建一个巡检自己的顶级目录（目录不能设外链、内嵌页面）。
func sysEditMenuCase(c *caseCtx, req *request) {
	sysAsPlatform(c, req)
	if c.variant == variantCreate {
		name := sysUnique("ApisweepMenu")
		req.body = map[string]any{"pid": 0, "name": name, "title": "接口巡检菜单", "path": "/" + name, "type": sysMenuDirectory,
			"status": sysStatusEnabled}
		return
	}
	items := sysItems(c.call("GET /admin/menu/list", c.env().platform, request{}))
	if len(items) == 0 {
		return
	}
	body := map[string]any{}
	for _, name := range sysMenuFields {
		body[name] = items[0][name]
	}
	req.body = body
}

// sysSortMenuCase：找一个有两个以上子菜单的菜单，按现在的顺序把全部子菜单提交一遍（排序要求列全同级菜单）。
func sysSortMenuCase(c *caseCtx, req *request) {
	sysAsPlatform(c, req)
	tree := c.call("GET /admin/menu/list", c.env().platform, request{})
	sysWalkRows(tree.Data, func(row map[string]any) bool {
		children, _ := row["children"].([]any)
		if len(children) < 2 {
			return false
		}
		ids := make([]any, 0, len(children))
		for _, child := range children {
			if m, ok := child.(map[string]any); ok {
				ids = append(ids, m["id"])
			}
		}
		req.body = map[string]any{"pid": row["id"], "ids": ids, "originalIds": ids}
		return true
	})
}

// sysCreateDict 用 who 的身份新建一个巡检字典（租户的编码不能用 sys_ 开头，那是平台字典），按编码从列表里找回编号。
func sysCreateDict(c *caseCtx, who identity) (string, string) {
	code := sysUnique("apisweep_dict")
	c.call("POST /admin/dict-type/create", who, request{body: map[string]any{"name": "接口巡检字典", "type": code,
		"status": sysStatusEnabled}})
	list := c.call("GET /admin/dict-type/list", who, request{query: sysPage(map[string]any{"type": code})})
	return sysStr(sysFindRow(list.Data, "type", code)["id"]), code
}

// sysDeletedDict 用平台管理员新建一个巡检字典再删掉，返回它在回收站里的编号：测试租户管理员没有回收站的恢复、
// 永久删除权限，回收站的这几个接口用平台管理员调。
func sysDeletedDict(c *caseCtx) string {
	id, _ := sysCreateDict(c, c.env().platform)
	c.call("POST /admin/dict-type/delete", c.env().platform, request{body: map[string]any{"ids": []any{id}}})
	return id
}

// sysDeletedListCase：巡检这次调用查字典类型；另外把回收站支持的每种资源都查一遍（每种资源查的是不同的表）。
// 测试租户管理员没有回收站权限，都用平台管理员查。
func sysDeletedListCase(c *caseCtx, req *request) {
	sysAsPlatform(c, req)
	req.query["resource"] = sysDictResource
	if c.variant != variantRequired {
		return
	}
	keys := make([]string, 0, len(recyclecatalog.DeletedDataResources))
	for key := range recyclecatalog.DeletedDataResources {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		c.call("GET /admin/deleted-data/list", c.env().platform, request{query: sysPage(map[string]any{"resource": key})})
	}
}

// sysCronTasks 返回平台定时任务里启用的任务，并发任务排在前面（并发任务已有排队的执行时还能再排一次）。
func sysCronTasks(c *caseCtx) []map[string]any {
	list := c.call("GET /admin/cron/list", c.env().platform, request{query: sysPage(nil)})
	var enabled []map[string]any
	for _, row := range sysItems(list) {
		if sysInt(row["status"]) == sysStatusEnabled {
			enabled = append(enabled, row)
		}
	}
	slices.SortStableFunc(enabled, func(a, b map[string]any) int {
		if fmt.Sprint(a["concurrent"]) == fmt.Sprint(b["concurrent"]) {
			return 0
		}
		if fmt.Sprint(a["concurrent"]) == "true" {
			return -1
		}
		return 1
	})
	return enabled
}

// sysCronRunCase：立即执行一个启用的任务；请求标识要 16~80 位字母、数字、下划线或短横线（防重复提交）。
func sysCronRunCase(c *caseCtx, req *request) {
	sysAsPlatform(c, req)
	req.body = map[string]any{"requestId": fmt.Sprintf("apisweep-run-%d", time.Now().UnixNano())}
	if tasks := sysCronTasks(c); len(tasks) > 0 {
		req.body["id"] = tasks[0]["id"]
	}
}

// sysCronConfirmCase：人工确认一条结果未知的执行（测试数据里有）。
func sysCronConfirmCase(c *caseCtx, req *request) {
	sysAsPlatform(c, req)
	logs := c.call("GET /admin/cron/log/list", c.env().platform, request{query: sysPage(map[string]any{"status": sysCronUnknown})})
	req.body = map[string]any{"result": "failed", "remark": "接口巡检人工确认"}
	if items := sysItems(logs); len(items) > 0 {
		req.body["ids"] = []any{items[0]["id"]}
	}
}

// sysCronRetryCase：重试一条失败的执行，只挑任务还启用的（停用、处理函数未注册的任务不能重试）。
// 前面的编辑可能改了任务定义（版本变了就不能重试），所以挨个试，取第一个能重试的；同一条重试是幂等的。
func sysCronRetryCase(c *caseCtx, req *request) {
	sysAsPlatform(c, req)
	enabled := map[string]bool{}
	for _, task := range sysCronTasks(c) {
		enabled[sysStr(task["id"])] = true
	}
	logs := c.call("GET /admin/cron/log/list", c.env().platform, request{query: sysPage(map[string]any{"status": sysCronFailed})})
	for _, row := range sysItems(logs) {
		if !enabled[sysStr(row["taskId"])] {
			continue
		}
		body := map[string]any{"id": row["id"]}
		if sysOK(c.call("POST /admin/cron/log/retry", c.env().platform, request{body: body})) {
			req.body = body
			return
		}
	}
}

// 新增独立父项，只调整本用例创建的同级项，不依赖其他巡检先后顺序。
func sysSortDeptCase(c *caseCtx, req *request) {
	sysAsPlatform(c, req)
	create := func(pid string) string {
		name := sysUnique("排序巡检")
		c.call("POST /admin/dept/create", c.env().platform, request{body: map[string]any{"name": name, "pid": pid, "status": sysStatusEnabled}})
		// 部门列表按上级分批返回，下级不在顶层一批里，按名称搜索找回新建的部门。
		tree := c.call("GET /admin/dept/list", c.env().platform, request{query: map[string]any{"keyword": name}})
		return sysStr(sysFindRow(tree.Data, "name", name)["id"])
	}
	pid := create("0")
	a, b := create(pid), create(pid)
	req.body = map[string]any{"pid": pid, "originalIds": []string{a, b}, "ids": []string{b, a}}
}

func sysSortMemberMenuCase(c *caseCtx, req *request) {
	create := func(pid string) string {
		name := sysUnique("order")
		result := c.call("POST /admin/member/menu/create", c.env().tenant, request{body: map[string]any{"name": name, "path": "/" + name, "menuType": "menu", "pid": pid, "status": sysStatusEnabled}})
		return bizText(bizDataOf(result)["id"])
	}
	who := c.env().tenant
	req.as = &who
	pid := create("0")
	a, b := create(pid), create(pid)
	req.body = map[string]any{"pid": pid, "originalIds": []string{a, b}, "ids": []string{b, a}}
}

// 用真实的 ids[]=... 请求验证数组绑定和大整数回显，防止查询参数丢失时悄悄退成前 50 条。
func (s *sweep) checkReferenceOptions(t *testing.T) {
	t.Helper()
	c := &caseCtx{s: s}
	first, _ := sysCreateDict(c, s.env.tenant)
	second, _ := sysCreateDict(c, s.env.tenant)
	choices := c.call("GET /admin/reference/options", s.env.tenant, request{query: map[string]any{"table": "sys_dict_type", "ids": []any{first, second}}})
	data, _ := choices.Data.(map[string]any)
	items, _ := data["items"].([]any)
	if len(items) != 2 || sysFindRow(items, "id", first) == nil || sysFindRow(items, "id", second) == nil {
		t.Errorf("reference lookup failed to return exactly the two selected dictionaries, code=%d size=%d", choices.Code, len(items))
	}
}

func writeSystemDicttypeCase(c *caseCtx, req *request) {
	if c.variant == variantCreate {
		req.body = map[string]any{"name": "接口巡检字典", "type": sysUnique("apisweep_dict"), "status": sysStatusEnabled}
		return
	}
	id, code := sysCreateDict(c, c.env().tenant)
	req.body = map[string]any{"id": id, "name": "接口巡检字典改名", "type": code, "status": sysStatusEnabled}
}
