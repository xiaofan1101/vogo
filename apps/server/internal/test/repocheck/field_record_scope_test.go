package repocheck

import (
	"encoding/json"
	"os"
	"sort"
	"testing"

	"vogo/internal/library/fieldpolicy"
)

// generatedResourcesFile 是代码生成器登记生成模块的清单（字段权限目录脚本也读它）。生成的模块按租户隔离、没有部门或
// 创建人范围（列表和编辑都只按 tenant_id），字段守卫按记录比对时不需要范围检查。
const generatedResourcesFile = "../../../hack/tools/field-catalog/generated-resources.json"

// generatedRecordsWithoutRowScope 读出生成模块的资源码；清单不存在时没有生成模块。
func generatedRecordsWithoutRowScope(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(generatedResourcesFile)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var registry map[string]json.RawMessage
	if err := json.Unmarshal(raw, &registry); err != nil {
		t.Fatalf("read %s: %v", generatedResourcesFile, err)
	}
	result := make(map[string]bool, len(registry))
	for resource := range registry {
		result[resource] = true
	}
	return result
}

// recordsWithoutRowScope 是字段守卫按记录比对、但没有行级数据范围的资源：这些记录对有菜单权限的操作人在租户内
// 全部可见（或只对平台管理员开放），比对字段不会泄露操作人看不到的值。新增资源时要么注册
// fieldpolicy.RegisterRecordAccess（复用服务写入时的范围检查），要么在这里写明理由。
var recordsWithoutRowScope = map[string]string{
	"config-center:app":         "配置中心按租户隔离，没有部门或创建人范围",
	"config-center:cluster":     "配置中心按租户隔离，没有部门或创建人范围",
	"config-center:environment": "配置中心按租户隔离，没有部门或创建人范围",
	"config-center:item":        "配置中心按租户隔离，没有部门或创建人范围",
	"config-center:link":        "配置中心按租户隔离，没有部门或创建人范围",
	"config-center:namespace":   "配置中心按租户隔离，没有部门或创建人范围",
	"dev:gen":                   "代码生成只对平台开放",
	"member:group":              "会员分组是租户级配置",
	"member:level":              "会员等级是租户级配置",
	"member:menu":               "会员菜单是租户级配置",
	"member:notice":             "会员公告是租户级配置",
	"monitor:alert-rule":        "监控告警规则是租户级配置",
	"sms:template":              "短信模板是租户级配置",
	"system:cron":               "定时任务是租户级配置",
	"system:dict-data":          "字典是租户级配置",
	"system:dict-type":          "字典是租户级配置",
	"system:gallery":            "图库是租户级配置，平台内置图片对租户只读",
	"system:menu":               "菜单归属由菜单服务按“已拥有”检查，不是数据范围",
	"system:notice":             "通知公告是租户级配置",
	"system:post":               "岗位是租户级配置",
	"system:role":               "角色管理由授予上限检查，不是数据范围",
	"tenant":                    "租户管理只对平台开放",
	"tenant:contract":           "合同只对平台开放",
	"tenant:invoice":            "发票只对平台开放",
	"tenant:package":            "套餐只对平台开放",
}

// 字段守卫先读已有记录、再比对只读字段。资源有行级数据范围却没注册范围检查时，范围外记录的字段值猜对猜错会得到
// 不同的错误，可以逐个猜出来；所以每个按记录比对的资源都必须明确选择一种口径。
func TestEveryRecordComparedByTheFieldGuardDeclaresItsScope(t *testing.T) {
	compared := map[string]bool{}
	for _, route := range fieldpolicy.Catalog.Routes {
		if route.RecordKey != "" && len(route.Inputs) > 0 {
			compared[route.Resource] = true
		}
	}
	if len(compared) == 0 {
		t.Fatal("no record-keyed write routes found in the field catalog")
	}
	resources := make([]string, 0, len(compared))
	for resource := range compared {
		resources = append(resources, resource)
	}
	sort.Strings(resources)
	generated := generatedRecordsWithoutRowScope(t)
	for _, resource := range resources {
		registered := fieldpolicy.HasRecordAccess(resource)
		_, exempt := recordsWithoutRowScope[resource]
		exempt = exempt || generated[resource]
		switch {
		case registered && exempt:
			t.Errorf("%s registers a data-scope check but is also listed as having no row scope", resource)
		case !registered && !exempt:
			t.Errorf("%s is compared by the field guard but neither registers a data-scope check nor explains why it has none", resource)
		}
	}
	for resource := range recordsWithoutRowScope {
		if !compared[resource] {
			t.Errorf("%s is listed as having no row scope but no record-keyed route uses it", resource)
		}
	}
}
