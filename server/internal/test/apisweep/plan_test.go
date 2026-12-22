package apisweep

import (
	"net/http"
	"sort"
	"strings"
)

// 巡检先按 setupSteps 做好准备，再按阶段调用全部接口，后面的阶段用前面响应里的编号：
//   - phaseRead：全部读接口，同时收集编号和行；
//   - phaseWrite：新建、编辑、保存、改状态等；
//   - phaseDestroy：删除、撤销、解绑、停用这类接口，尽量删巡检自己新建的行；
//   - phaseFinal：退出登录、改密码、注销账号，会让巡检的登录失效，放到最后；支付回调也放这里（见 phaseOf）。
const (
	phaseRead = iota
	phaseWrite
	phaseDestroy
	phaseFinal
)

var phaseNames = []string{"读", "写", "删", "收尾"}

var destroyVerbs = map[string]bool{
	"delete": true, "remove": true, "purge": true, "revoke": true, "cancel": true, "unbind": true, "disable": true,
	"lock": true, "reset": true, "reset-password": true, "history-remove": true, "drain": true, "stop": true,
	"clear": true, "destroy": true, "archive": true, "kick": true, "force-logout": true,
}

// 只有退出和修改密码会终止会话。目录密码登录和会员密码再验证都在写阶段完成，
// 前者还需要管理员在退出之前创建身份源。
var finalVerbs = map[string]bool{"logout": true, "change-password": true}

func phaseOf(op *operation) int {
	verb := op.verb()
	switch {
	case finalVerbs[verb] || strings.Contains(op.Path, "/account/delete") || strings.Contains(op.Path, "/password/change") ||
		strings.Contains(op.Path, "/password/set"):
		return phaseFinal
	case strings.HasPrefix(op.Path, apiPrefix+"/payment/"):
		// 支付回调的用例要启用真实的支付渠道；启用后关单、取消续费都要先去渠道关闭交易（巡检里外连被挡），
		// 所以放到最后，那时订单相关的接口都调完了。
		return phaseFinal
	case op.Method == http.MethodGet:
		return phaseRead
	case destroyVerbs[verb]:
		return phaseDestroy
	}
	return phaseWrite
}

// ordered 按阶段排好接口；同一阶段里不带必填参数的（列表、新建）在前，带必填参数的（详情、编辑）在后，
// 后者要用前者响应里的编号；其余保持接口文档的顺序。
func ordered(ops []*operation) []*operation {
	out := append([]*operation(nil), ops...)
	sort.SliceStable(out, func(i, j int) bool {
		if pi, pj := phaseOf(out[i]), phaseOf(out[j]); pi != pj {
			return pi < pj
		}
		return len(out[i].required) == 0 && len(out[j].required) > 0
	})
	return out
}

// variantsFor 是一个接口要按哪几种填法各调一次。
func variantsFor(op *operation) []string {
	if op.Method == http.MethodGet {
		if hasOptionalFilters(op) {
			return []string{variantRequired, variantFull}
		}
		return []string{variantRequired}
	}
	switch op.verb() {
	case "update":
		if op.bodySchema != nil && op.bodySchema.Properties["id"] != nil {
			return []string{variantUpdate}
		}
	case "create", "add":
		return []string{variantCreate}
	}
	return []string{variantRoundTrip, variantRequired}
}

// hasOptionalFilters 判断读接口有没有分页以外的可选条件。
func hasOptionalFilters(op *operation) bool {
	for name := range op.queryParams {
		if name != "page" && name != "pageSize" && !op.required[name] {
			return true
		}
	}
	return false
}

// identitiesFor 是调用接口时依次尝试的身份：平台接口用平台管理员；其余后台接口先用测试租户管理员（租户数据是
// 性能测试的重点），没有权限再换平台管理员。会员接口先用会员再匿名，开放接口由对应的用例提供专属凭据。
// 其余接口按测试租户的域名匿名访问。
func (e *env) identitiesFor(op *operation) []identity {
	path := strings.TrimPrefix(op.Path, apiPrefix)
	switch {
	case strings.HasPrefix(path, "/admin/platform/") || strings.HasPrefix(path, "/admin/server-center/"):
		return []identity{e.platform}
	case strings.HasPrefix(path, "/admin/auth/") && !op.needsAuth():
		return []identity{e.tenantAn}
	case strings.HasPrefix(path, "/admin/"):
		return []identity{e.tenant, e.platform}
	case strings.HasPrefix(path, "/member/") || strings.HasPrefix(path, "/developer/"):
		return []identity{e.member, e.tenantAn}
	}
	return []identity{e.tenantAn, e.anon}
}
