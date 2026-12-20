package apisweep

import (
	"maps"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/library/listfilter"
)

// 完整筛选和逐列排序使用同一份资源目录。
func listSortFields(op *operation) []string {
	resource := map[string]string{
		"GET /admin/config-center/apps":                    "configApp",
		"GET /admin/attachment/list":                       "attachment",
		"GET /admin/agent-manager/certificate-authorities": "taskCA",
		"GET /admin/cms/doc/category/list":                 "docCategory",
		"GET /admin/platform/commerce/contract/list":       "tenantContract",
		"GET /admin/platform/commerce/invoice/list":        "tenantInvoice",
		"GET /admin/platform/commerce/order/list":          "tenantOrder",
		"GET /admin/platform/commerce/payment/list":        "tenantPayment",
		"GET /admin/platform/commerce/refund/list":         "tenantRefund",
		"GET /admin/config/changes":                        "configChange",
		"GET /admin/config/security/changes":               "configChange",
		"GET /admin/cron/log/list":                         "cronLog",
		"GET /admin/agent-manager/diagnostics":             "taskDiagnostic",
		"GET /admin/dict-data/list":                        "dictData",
		"GET /admin/dict-type/list":                        "dictType",
		"GET /admin/export-task/list":                      "exportTask",
		"GET /admin/flow-center/definitions":               "flowDefinition",
		"GET /admin/platform/gen/list":                     "gen",
		"GET /admin/config-center/items":                   "configItem",
		"GET /admin/job-center/jobs":                       "job",
		"GET /admin/sms/log/list":                          "smsLog",
		"GET /admin/login-log/list":                        "loginLog",
		"GET /admin/agent-manager/nodes":                   "taskNode",
		"GET /admin/notification-center/deliveries":        "delivery",
		"GET /admin/notification-center/templates":         "templates",
		"GET /admin/oper-log/list":                         "operLog",
		"GET /admin/platform/agent-manager/environments":   "taskEnvironment",
		"GET /admin/post/list":                             "post",
		"GET /admin/role/list":                             "role",
		"GET /admin/agent-manager/environments":            "taskEnvironment",
		"GET /admin/subscription/order/list":               "subscription",
		"GET /admin/sms/template/list":                     "smsTemplate",
		"GET /admin/platform/backup/list":                  "tenantBackup",
		"GET /admin/data-export/list":                      "dataExport",
		"GET /admin/platform/tenant/list":                  "tenant",
		"GET /admin/member/balance-log/list":               "memberBalanceLog",
		"GET /admin/member/checkin/list":                   "memberCheckin",
		"GET /admin/member/group/list":                     "memberGroup",
		"GET /admin/member/level/list":                     "memberLevel",
		"GET /admin/member/list":                           "member",
		"GET /admin/member/login-log/list":                 "memberLoginLog",
		"GET /admin/member/notice/list":                    "memberNotice",
		"GET /admin/member/points-log/list":                "memberPointsLog",
		"GET /admin/platform/package/list":                 "tenantPackage",
		"GET /admin/user/list":                             "user",
	}[op.key()]
	return listfilter.Catalog[resource].Sortable
}

// 复用成功的真实列表请求，保留父级、租户、部门等固定条件。两种方向都执行，让 SQL 性能采集覆盖反向扫描。
func (s *sweep) checkListOrder(t *testing.T, op *operation, who identity, req request) {
	t.Helper()
	fields := listSortFields(op)
	if len(fields) == 0 {
		t.Errorf("%s 缺少排序巡检资源", op.key())
		return
	}
	req.query = maps.Clone(req.query)
	if req.query == nil {
		req.query = map[string]any{}
	}
	for _, field := range fields {
		for _, direction := range []string{"asc", "desc"} {
			req.query["sortBy"] = field
			req.query["sortDirection"] = direction
			res := s.do(op, who, "sort-"+field+"-"+direction, req)
			if res.Status != 200 || res.Code != consts.CodeSuccess {
				t.Errorf("%s %s %s 查询失败，HTTP %d 业务码 %d", op.key(), field, direction, res.Status, res.Code)
			}
		}
	}
}
