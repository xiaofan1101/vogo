package apisweep

import (
	"maps"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/library/listfilter"
)

// 复用成功的真实列表请求，保留父级、租户、部门等固定条件。两种方向都执行，让 SQL 性能采集覆盖反向扫描。
func (s *sweep) checkListOrder(t *testing.T, op *operation, who identity, req request) {
	t.Helper()
	resource := map[string]string{
		"AppListReq":                        "configApp",
		"AttachmentListReq":                 "attachment",
		"CertificateAuthorityListReq":       "taskCA",
		"CmsDocumentCategoryListReq":        "docCategory",
		"CommerceContractListReq":           "tenantContract",
		"CommerceInvoiceListReq":            "tenantInvoice",
		"CommerceOrderListReq":              "tenantOrder",
		"CommercePaymentListReq":            "tenantPayment",
		"CommerceRefundListReq":             "tenantRefund",
		"ConfigChangeListReq":               "configChange",
		"CronLogListReq":                    "cronLog",
		"DiagnosticListReq":                 "taskDiagnostic",
		"DictDataListReq":                   "dictData",
		"DictTypeListReq":                   "dictType",
		"ExportTaskListReq":                 "exportTask",
		"FlowDefinitionsReq":                "flowDefinition",
		"GenCodesListReq":                   "gen",
		"ItemListReq":                       "configItem",
		"JobListReq":                        "job",
		"LogListReq":                        "smsLog",
		"LoginLogListReq":                   "loginLog",
		"NodeListReq":                       "taskNode",
		"NotificationDeliveriesReq":         "delivery",
		"NotificationMessageTemplatesReq":   "templates",
		"OperLogListReq":                    "operLog",
		"PlatformRuntimeEnvironmentListReq": "taskEnvironment",
		"PostListReq":                       "post",
		"RoleListReq":                       "role",
		"RuntimeEnvironmentListReq":         "taskEnvironment",
		"SubscriptionOrderListReq":          "subscription",
		"TemplateListReq":                   "smsTemplate",
		"TenantBackupListReq":               "tenantBackup",
		"TenantDataExportListReq":           "dataExport",
		"TenantListReq":                     "tenant",
		"TenantMemberBalanceLogListReq":     "memberBalanceLog",
		"TenantMemberCheckinListReq":        "memberCheckin",
		"TenantMemberGroupListReq":          "memberGroup",
		"TenantMemberLevelListReq":          "memberLevel",
		"TenantMemberListReq":               "member",
		"TenantMemberLoginLogListReq":       "memberLoginLog",
		"TenantMemberNoticeListReq":         "memberNotice",
		"TenantMemberPointsLogListReq":      "memberPointsLog",
		"TenantPackageListReq":              "tenantPackage",
		"UserListReq":                       "user",
	}[op.RequestType]
	if resource == "" {
		t.Errorf("%s 缺少排序巡检资源", op.key())
		return
	}
	req.query = maps.Clone(req.query)
	if req.query == nil {
		req.query = map[string]any{}
	}
	for _, field := range listfilter.Catalog[resource].Sortable {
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
