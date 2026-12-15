package apisweep

import (
	"fmt"
	"strconv"
	"sync"

	"vogo/internal/consts"
)

// system 组（身份源、后台认证、用户、角色、部门、菜单、字典类型、回收站、定时任务、附件、存储配置）的用例。
// 用例尽量走真实接口造前置数据：先建巡检自己的账号、角色、部门、字典、身份源，再对它们做改状态、删除、锁定这类操作，
// 不碰测试数据里被别处用到的记录，也不碰巡检自己的三个登录账号。按模块分在 cases_system_*_test.go 里，这里登记。
func init() {
	registerCases(systemAccountCases())
	registerCases(systemIdentityCases())
	registerCases(systemCatalogCases())
	registerCases(systemFileCases())
	registerExpected(map[string]string{
		"POST /admin/auth/identity/password": "LDAP/AD 账号密码登录要连企业的 LDAP 服务器校验密码；巡检里没有 LDAP 服务，" +
			"外连也被挡住，只能走到「目录不可用」",
		"POST /admin/identity-source/apply": "应用同步预览要一份状态为 ready 的预览：预览由后台任务连企业目录（LDAP、企业微信等）" +
			"拉取快照后才变成 ready，巡检里外连被挡，预览只能停在 queued",
		"POST /admin/dept/member-associate": "关联的两条员工记录都要来自目录同步（primary_identity_id 非空、来自不同身份源），" +
			"员工记录只有同步企业目录时才会生成，巡检里连不上外部目录",
	})
}

// 各模块通用的启用、停用状态值。
const (
	sysStatusEnabled  = 1
	sysStatusDisabled = 2
)

// systemState 是 system 组用例之间共用的前置数据（巡检自己建的账号、角色、身份源等），按一轮巡检区分。
type systemState struct {
	accounts map[string]*sysAccount
	sources  map[string]*sysSourceRef
	idp      *sysSAMLIdP
	samlDone bool // SAML 登录已经完整走过一次，身份源下有了外部身份绑定
}

var (
	systemStatesMu sync.Mutex
	systemStates   = map[*sweep]*systemState{}
)

func sysState(c *caseCtx) *systemState {
	systemStatesMu.Lock()
	defer systemStatesMu.Unlock()
	st := systemStates[c.s]
	if st == nil {
		st = &systemState{accounts: map[string]*sysAccount{}, sources: map[string]*sysSourceRef{}}
		systemStates[c.s] = st
	}
	return st
}

// sysUnique 生成巡检用的唯一名字（编码、用户名这类要唯一的字段）。
func sysUnique(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, uniqueSeq.Add(1))
}

// sysData 返回响应 data 里的对象；不是对象时返回空表。
func sysData(res response) map[string]any {
	if m, ok := res.Data.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func sysStr(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// sysInt 把响应里的数字（json.Number 或数字字符串）转成 int，转不了时返回 0。
func sysInt(v any) int {
	n, _ := strconv.Atoi(sysStr(v))
	return n
}

// sysFindRow 在响应数据里（列表的 items、树的 children 都会找）找第一个 key 字段等于 want 的对象。
func sysFindRow(data any, key, want string) map[string]any {
	var found map[string]any
	sysWalkRows(data, func(row map[string]any) bool {
		if sysStr(row[key]) == want {
			found = row
			return true
		}
		return false
	})
	return found
}

// sysWalkRows 深度优先遍历数据里的每个对象，visit 返回 true 时停止。
func sysWalkRows(data any, visit func(map[string]any) bool) bool {
	switch v := data.(type) {
	case map[string]any:
		if visit(v) {
			return true
		}
		for _, child := range v {
			if sysWalkRows(child, visit) {
				return true
			}
		}
	case []any:
		for _, item := range v {
			if sysWalkRows(item, visit) {
				return true
			}
		}
	}
	return false
}

// sysItems 返回列表响应的行：data.items 或 data 本身是数组。
func sysItems(res response) []map[string]any {
	list, _ := res.Data.([]any)
	if items, ok := sysData(res)["items"].([]any); ok {
		list = items
	}
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		if row, ok := item.(map[string]any); ok {
			out = append(out, row)
		}
	}
	return out
}

// sysOK 判断调用是否成功（和巡检记录结果的判断一致）。
func sysOK(res response) bool {
	return res.Status < 400 && res.Code == consts.CodeSuccess
}

// sysPage 是列表接口的第一页，extra 是附加的筛选条件。
func sysPage(extra map[string]any) map[string]any {
	const pageSize = 100
	query := map[string]any{"page": 1, "pageSize": pageSize}
	for name, value := range extra {
		query[name] = value
	}
	return query
}

// sysAsPlatform 让接口只用平台管理员调：这些是平台专属的接口，测试租户管理员调只会得到「无权限」。
func sysAsPlatform(c *caseCtx, req *request) {
	who := c.env().platform
	req.as = &who
}

func sysAsTenant(c *caseCtx, req *request) {
	who := c.env().tenant
	req.as = &who
}
