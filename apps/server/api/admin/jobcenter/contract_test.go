package jobcenter

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

func TestAdminJobCenterMetaPaths(t *testing.T) {
	tests := []struct {
		req    any
		path   string
		method string
	}{
		{OverviewReq{}, "/overview", "get"},
		{JobListReq{}, "/jobs", "get"},
		{JobOptionsReq{}, "/jobs/options", "get"},
		{JobDetailReq{}, "/jobs/detail", "get"},
		{JobSaveReq{}, "/jobs/save", "post"},
		{JobDeleteReq{}, "/jobs/delete", "post"},
		{JobStatusReq{}, "/jobs/status", "post"},
		{JobTriggerReq{}, "/jobs/trigger", "post"},
		{ExecutionListReq{}, "/executions", "get"},
		{ExecutionDetailReq{}, "/executions/detail", "get"},
		{ExecutionShardAttemptsReq{}, "/executions/shard-attempts", "get"},
		{ExecutionShardResultReq{}, "/executions/shard-result", "get"},
		{ExecutionCancelReq{}, "/executions/cancel", "post"},
		{ExecutionRetryReq{}, "/executions/retry", "post"},
		{ExecutionLogsReq{}, "/executions/logs", "get"},
		{AlertRuleListReq{}, "/alert-rules", "get"},
		{AlertRuleSaveReq{}, "/alert-rules/save", "post"},
		{AlertRuleDeleteReq{}, "/alert-rules/delete", "post"},
		{AlertRuleStatusReq{}, "/alert-rules/status", "post"},
		{AlertEventListReq{}, "/alert-events", "get"},
		{AlertEventRetryReq{}, "/alert-events/retry", "post"},
		{AlertEventCancelReq{}, "/alert-events/cancel", "post"},
	}
	for _, test := range tests {
		meta, ok := reflect.TypeOf(test.req).FieldByName("Meta")
		if !ok {
			t.Fatalf("%T is missing g.Meta", test.req)
		}
		got := string(meta.Tag)
		if !strings.Contains(got, `path:"`+test.path+`"`) || !strings.Contains(got, `method:"`+test.method+`"`) {
			t.Fatalf("%T meta = %s", test.req, got)
		}
	}
}

func TestAdminTriggerParamsDoNotUseStringLengthValidation(t *testing.T) {
	field, ok := reflect.TypeOf(JobTriggerReq{}).FieldByName("Params")
	if !ok || strings.Contains(field.Tag.Get("v"), "length:") {
		t.Fatalf("manual trigger parameter maps must use serialized-byte service validation: %s", field.Tag.Get("v"))
	}
	request := JobTriggerReq{Id: 1, Params: map[string]any{"payload": strings.Repeat("x", 2048)}}
	if err := g.Validator().Data(request).Run(context.Background()); err != nil {
		t.Fatalf("valid manual trigger params below the service byte limit rejected: %v", err)
	}
}

func TestAdminJobCenterIDsAndFlagsUseStableJSONTypes(t *testing.T) {
	if _, ok := reflect.TypeOf(ExecutionItem{}).FieldByName("HandlerType"); !ok {
		t.Fatal("execution contract must expose snapshot handlerType for script-action authorization UX")
	}
	for _, item := range []struct {
		target any
		fields []string
	}{
		{JobItem{}, []string{"Id", "EnvironmentId"}},
		{JobOption{}, []string{"Id"}},
		{JobDetailRes{}, []string{"Id", "EnvironmentId"}},
		{ExecutionItem{}, []string{"Id", "JobId"}},
		{ExecutionShardItem{}, []string{"Id", "ExecutionId"}},
		{ExecutionAttemptItem{}, []string{"Id", "ExecutionId", "ShardId"}},
		{AlertRuleItem{}, []string{"Id", "JobId"}},
		{AlertEventItem{}, []string{"Id", "RuleId", "JobId", "ExecutionId"}},
	} {
		for _, fieldName := range item.fields {
			field, ok := reflect.TypeOf(item.target).FieldByName(fieldName)
			if !ok || !strings.Contains(field.Tag.Get("json"), ",string") {
				t.Fatalf("%T.%s must serialize as a JSON string", item.target, fieldName)
			}
		}
	}
	for _, item := range []struct {
		target any
		field  string
	}{
		{JobSaveReq{}, "ApiTriggerEnabled"},
		{JobSaveReq{}, "Enabled"},
		{AlertRuleSaveReq{}, "Enabled"},
	} {
		field, ok := reflect.TypeOf(item.target).FieldByName(item.field)
		if !ok || field.Type.Kind() != reflect.Bool {
			t.Fatalf("%T.%s must be bool", item.target, item.field)
		}
	}
}

func TestJobEnumsAreExplicitAndBounded(t *testing.T) {
	if got := []string{JobStatusDisabled, JobStatusEnabled}; !reflect.DeepEqual(got, []string{"disabled", "enabled"}) {
		t.Fatalf("job status contract changed: %#v", got)
	}
	if got := []string{MisfirePolicyIgnore, MisfirePolicyFireOnce, MisfirePolicyCatchUp}; !reflect.DeepEqual(got, []string{"ignore", "fire_once", "catch_up"}) {
		t.Fatalf("misfire contract changed: %#v", got)
	}
}

func validJobSaveRequest() JobSaveReq {
	return JobSaveReq{EnvironmentId: 1, Code: "daily-report", Name: "daily report", TriggerType: "none", HandlerType: "http", ShardCount: 1, MaxConcurrency: 1}
}

// 修复前取消、重试原因和任务定义的描述、选择器、依赖、Cron、时区以及手动触发幂等键都没有长度上限。
func TestJobCenterWriteRequestsBoundTextAndCollections(t *testing.T) {
	ctx := context.Background()
	selector := make(map[string]string, 21)
	dependencies := make([]JobDependencyInput, 0, 21)
	for index := 0; index < 21; index++ {
		selector[strings.Repeat("k", index+1)] = "v"
		dependencies = append(dependencies, JobDependencyInput{JobId: int64(index + 1), Condition: "success"})
	}
	if err := g.Validator().Data(validJobSaveRequest()).Run(ctx); err != nil {
		t.Fatalf("baseline job request rejected: %v", err)
	}
	if err := g.Validator().Data(ExecutionCancelReq{Id: 1, Reason: strings.Repeat("因", 500)}).Run(ctx); err != nil {
		t.Fatalf("reason at the limit rejected: %v", err)
	}
	oversized := map[string]any{
		"cancel reason":   ExecutionCancelReq{Id: 1, Reason: strings.Repeat("因", 501)},
		"retry reason":    ExecutionRetryReq{Id: 1, Reason: strings.Repeat("因", 501)},
		"trigger request": JobTriggerReq{Id: 1, RequestId: strings.Repeat("r", 65)},
	}
	for name, mutate := range map[string]func(*JobSaveReq){
		"description":    func(req *JobSaveReq) { req.Description = strings.Repeat("述", 2001) },
		"agent selector": func(req *JobSaveReq) { req.AgentSelector = selector },
		"dependencies":   func(req *JobSaveReq) { req.Dependencies = dependencies },
		"cron":           func(req *JobSaveReq) { req.CronExpression = strings.Repeat("*", 129) },
		"timezone":       func(req *JobSaveReq) { req.Timezone = strings.Repeat("z", 65) },
	} {
		request := validJobSaveRequest()
		mutate(&request)
		oversized["job "+name] = request
	}
	for name, request := range oversized {
		if err := g.Validator().Data(request).Run(ctx); err == nil {
			t.Errorf("%s accepted an oversized value", name)
		}
	}
}

func manyIDs(count int) []int64 {
	ids := make([]int64, count)
	for index := range ids {
		ids[index] = int64(index + 1)
	}
	return ids
}

func repeatedStrings(value string, count int) []string {
	values := make([]string, count)
	for index := range values {
		values[index] = value
	}
	return values
}

// 告警规则的接收人、事件和批量操作 ID 在入口按服务层上限拦截：接收人最多 20 个，每个不超过 2048 个字符，批量最多 100 项。
func TestJobCenterAlertAndBatchRequestsBoundCollections(t *testing.T) {
	ctx := context.Background()
	webhook := "https://example.com/" + strings.Repeat("p", 2048-len("https://example.com/"))
	valid := AlertRuleSaveReq{
		Name: strings.Repeat("规", 128), EventTypes: []string{"failed", "timed_out"}, Channel: "webhook",
		Receivers: repeatedStrings(webhook, 20), CooldownSeconds: 300,
	}
	if err := g.Validator().Data(valid).Run(ctx); err != nil {
		t.Fatalf("alert rule at every limit rejected: %v", err)
	}
	if err := g.Validator().Data(JobDeleteReq{Ids: manyIDs(100)}).Run(ctx); err != nil {
		t.Fatalf("batch of 100 ids rejected: %v", err)
	}
	oversized := map[string]any{
		"job delete ids":       JobDeleteReq{Ids: manyIDs(101)},
		"job status ids":       JobStatusReq{Ids: manyIDs(101)},
		"alert delete ids":     AlertRuleDeleteReq{Ids: manyIDs(101)},
		"agent config ids":     TaskAgentConfigurationStatusReq{Ids: manyIDs(101)},
		"job keyword":          JobListReq{Keyword: strings.Repeat("k", 101), PageReq: PageReq{Page: 1, PageSize: 20}},
		"execution log cursor": ExecutionLogsReq{ExecutionId: 1, Cursor: strings.Repeat("c", 65), Limit: 200},
	}
	for name, mutate := range map[string]func(*AlertRuleSaveReq){
		"name":            func(req *AlertRuleSaveReq) { req.Name = strings.Repeat("规", 129) },
		"event types":     func(req *AlertRuleSaveReq) { req.EventTypes = []string{"failed", "timed_out", "failed"} },
		"receiver count":  func(req *AlertRuleSaveReq) { req.Receivers = repeatedStrings("https://example.com/hook", 21) },
		"receiver length": func(req *AlertRuleSaveReq) { req.Receivers = []string{webhook + "x"} },
	} {
		request := valid
		mutate(&request)
		oversized["alert "+name] = request
	}
	for name, request := range oversized {
		if err := g.Validator().Data(request).Run(ctx); err == nil {
			t.Errorf("%s accepted an oversized value", name)
		}
	}
}
