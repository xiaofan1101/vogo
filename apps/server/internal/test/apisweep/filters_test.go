package apisweep

import (
	"encoding/json"
	"os"
	"strings"
	"time"
)

// catalogPath 是列表高级筛选的字段目录（后端校验和前端界面共用）。
const catalogPath = "../../library/listfilter/catalog.json"

// filterResources 是带高级筛选参数的列表接口用的目录资源。
var filterResources = map[string]string{
	"/admin/cms/article/list": "cmsArticle", "/admin/cron/list": "cron", "/admin/dict-data/list": "dictData",
	"/admin/dict-type/list": "dictType", "/admin/job-center/agent-configurations": "taskConfiguration",
	"/admin/job-center/jobs": "job", "/admin/member/balance-log/list": "memberBalanceLog",
	"/admin/member/checkin/list": "memberCheckin", "/admin/member/group/list": "memberGroup",
	"/admin/member/level/list": "memberLevel", "/admin/member/list": "member",
	"/admin/member/login-log/list": "memberLoginLog", "/admin/member/notice/list": "memberNotice",
	"/admin/member/points-log/list": "memberPointsLog", "/admin/notice/list": "notice",
	"/admin/platform/backup/list": "tenantBackup", "/admin/post/list": "post", "/admin/role/list": "role",
	"/admin/sms/log/list": "smsLog", "/admin/sms/template/list": "smsTemplate", "/admin/user/list": "user",
}

type catalogResource struct {
	Fields []struct {
		Key     string   `json:"key"`
		Kind    string   `json:"kind"`
		Choices []string `json:"choices"`
	} `json:"fields"`
}

// filtersFor 给列表接口的每个可筛选字段填一个合法条件，覆盖每个字段拼出的 SQL；不在目录里的接口传空条件。
func filtersFor(path string) string {
	resource, ok := filterResources[strings.TrimPrefix(path, apiPrefix)]
	if !ok {
		return "{}"
	}
	raw, err := os.ReadFile(catalogPath)
	if err != nil {
		return "{}"
	}
	var catalog map[string]catalogResource
	if json.Unmarshal(raw, &catalog) != nil {
		return "{}"
	}
	now := time.Now()
	from, to := now.AddDate(0, 0, -30), now.AddDate(0, 0, 1)
	filters := map[string]any{}
	for _, f := range catalog[resource].Fields {
		switch f.Kind {
		case "text":
			filters[f.Key] = "租户测试"
		case "integer":
			filters[f.Key] = map[string]string{"min": "0", "max": "1000000"}
		case "decimal":
			filters[f.Key] = map[string]string{"min": "0", "max": "1"}
		case "timestamp":
			filters[f.Key] = map[string]string{"from": from.Format(time.RFC3339), "to": to.Format(time.RFC3339)}
		case "date":
			filters[f.Key] = map[string]string{"from": from.Format(time.DateOnly), "to": to.Format(time.DateOnly)}
		case "id":
			filters[f.Key] = "1"
		case "boolean":
			filters[f.Key] = false
		case "enum":
			if len(f.Choices) > 0 {
				filters[f.Key] = f.Choices[0]
			}
		}
	}
	encoded, err := json.Marshal(filters)
	if err != nil {
		return "{}"
	}
	return string(encoded)
}
