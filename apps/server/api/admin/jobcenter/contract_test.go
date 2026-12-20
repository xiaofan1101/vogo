package jobcenter_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	jobcenterapi "vogo/api/admin/jobcenter"
	agentconfigurationsv1 "vogo/api/admin/jobcenter/agentconfigurations/v1"
	alerteventv1 "vogo/api/admin/jobcenter/alertevent/v1"
	alertrulev1 "vogo/api/admin/jobcenter/alertrule/v1"
	executionv1 "vogo/api/admin/jobcenter/execution/v1"
	jobv1 "vogo/api/admin/jobcenter/job/v1"
	overviewv1 "vogo/api/admin/jobcenter/overview/v1"
)

func TestAdminJobCenterMetaPaths(t *testing.T) {
	tests := []struct {
		req    any
		path   string
		method string
	}{
		{overviewv1.OverviewReq{}, "/overview", "get"},
		{jobv1.GetListReq{}, "/jobs", "get"},
		{jobv1.OptionsReq{}, "/jobs/options", "get"},
		{jobv1.GetOneReq{}, "/jobs/detail", "get"},
		{jobv1.CreateReq{Fields: jobv1.Fields{}}, "/jobs/create", "post"},
		{jobv1.DeleteReq{}, "/jobs/delete", "post"},
		{jobv1.StatusReq{}, "/jobs/status", "post"},
		{jobv1.TriggerReq{}, "/jobs/trigger", "post"},
		{executionv1.GetListReq{}, "/executions", "get"},
		{executionv1.GetOneReq{}, "/executions/detail", "get"},
		{executionv1.ShardAttemptsReq{}, "/executions/shard-attempts", "get"},
		{executionv1.ShardResultReq{}, "/executions/shard-result", "get"},
		{executionv1.CancelReq{}, "/executions/cancel", "post"},
		{executionv1.RetryReq{}, "/executions/retry", "post"},
		{executionv1.LogsReq{}, "/executions/logs", "get"},
		{alertrulev1.GetListReq{}, "/alert-rules", "get"},
		{alertrulev1.CreateReq{Fields: alertrulev1.Fields{}}, "/alert-rules/create", "post"},
		{alertrulev1.DeleteReq{}, "/alert-rules/delete", "post"},
		{alertrulev1.StatusReq{}, "/alert-rules/status", "post"},
		{alerteventv1.GetListReq{}, "/alert-events", "get"},
		{alerteventv1.RetryReq{}, "/alert-events/retry", "post"},
		{alerteventv1.CancelReq{}, "/alert-events/cancel", "post"},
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
	field, ok := reflect.TypeOf(jobv1.TriggerReq{}).FieldByName("Params")
	if !ok || strings.Contains(field.Tag.Get("v"), "length:") {
		t.Fatalf("manual trigger parameter maps must use serialized-byte service validation: %s", field.Tag.Get("v"))
	}
	request := jobv1.TriggerReq{Id: 1, Params: map[string]any{"payload": strings.Repeat("x", 2048)}}
	if err := g.Validator().Data(request).Run(context.Background()); err != nil {
		t.Fatalf("valid manual trigger params below the service byte limit rejected: %v", err)
	}
}

func TestAdminJobCenterIDsAndFlagsUseStableJSONTypes(t *testing.T) {
	if _, ok := reflect.TypeOf(executionv1.Item{}).FieldByName("HandlerType"); !ok {
		t.Fatal("execution contract must expose snapshot handlerType for script-action authorization UX")
	}
	for _, item := range []struct {
		target any
		fields []string
	}{
		{jobv1.Item{}, []string{"Id", "EnvironmentId"}},
		{jobv1.Option{}, []string{"Id"}},
		{jobv1.GetOneRes{}, []string{"Id", "EnvironmentId"}},
		{executionv1.Item{}, []string{"Id", "JobId"}},
		{executionv1.ShardItem{}, []string{"Id", "ExecutionId"}},
		{executionv1.AttemptItem{}, []string{"Id", "ExecutionId", "ShardId"}},
		{alertrulev1.Item{}, []string{"Id", "JobId"}},
		{alerteventv1.Item{}, []string{"Id", "RuleId", "JobId", "ExecutionId"}},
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
		{jobv1.CreateReq{Fields: jobv1.Fields{}}, "ApiTriggerEnabled"},
		{jobv1.CreateReq{Fields: jobv1.Fields{}}, "Enabled"},
		{alertrulev1.CreateReq{Fields: alertrulev1.Fields{}}, "Enabled"},
	} {
		field, ok := reflect.TypeOf(item.target).FieldByName(item.field)
		if !ok || field.Type.Kind() != reflect.Bool {
			t.Fatalf("%T.%s must be bool", item.target, item.field)
		}
	}
}

func TestJobEnumsAreExplicitAndBounded(t *testing.T) {
	if got := []string{jobcenterapi.JobStatusDisabled, jobcenterapi.JobStatusEnabled}; !reflect.DeepEqual(got, []string{"disabled", "enabled"}) {
		t.Fatalf("job status contract changed: %#v", got)
	}
	if got := []string{jobcenterapi.MisfirePolicyIgnore, jobcenterapi.MisfirePolicyFireOnce, jobcenterapi.MisfirePolicyCatchUp}; !reflect.DeepEqual(got, []string{"ignore", "fire_once", "catch_up"}) {
		t.Fatalf("misfire contract changed: %#v", got)
	}
}

func validJobSaveRequest() jobv1.CreateReq {
	return jobv1.CreateReq{Fields: jobv1.Fields{EnvironmentId: 1, Code: "daily-report", Name: "daily report", TriggerType: "none", HandlerType: "http", ShardCount: 1, MaxConcurrency: 1}}
}

// 修复前取消、重试原因和任务定义的描述、选择器、依赖、Cron、时区以及手动触发幂等键都没有长度上限。
func TestJobCenterWriteRequestsBoundTextAndCollections(t *testing.T) {
	ctx := context.Background()
	selector := make(map[string]string, 21)
	dependencies := make([]jobv1.DependencyInput, 0, 21)
	for index := 0; index < 21; index++ {
		selector[strings.Repeat("k", index+1)] = "v"
		dependencies = append(dependencies, jobv1.DependencyInput{JobId: int64(index + 1), Condition: "success"})
	}
	if err := g.Validator().Data(validJobSaveRequest()).Run(ctx); err != nil {
		t.Fatalf("baseline job request rejected: %v", err)
	}
	if err := g.Validator().Data(executionv1.CancelReq{Id: 1, Reason: strings.Repeat("因", 500)}).Run(ctx); err != nil {
		t.Fatalf("reason at the limit rejected: %v", err)
	}
	oversized := map[string]any{
		"cancel reason":   executionv1.CancelReq{Id: 1, Reason: strings.Repeat("因", 501)},
		"retry reason":    executionv1.RetryReq{Id: 1, Reason: strings.Repeat("因", 501)},
		"trigger request": jobv1.TriggerReq{Id: 1, RequestId: strings.Repeat("r", 65)},
	}
	for name, mutate := range map[string]func(*jobv1.CreateReq){
		"description":    func(req *jobv1.CreateReq) { req.Description = strings.Repeat("述", 2001) },
		"agent selector": func(req *jobv1.CreateReq) { req.AgentSelector = selector },
		"dependencies":   func(req *jobv1.CreateReq) { req.Dependencies = dependencies },
		"cron":           func(req *jobv1.CreateReq) { req.CronExpression = strings.Repeat("*", 129) },
		"timezone":       func(req *jobv1.CreateReq) { req.Timezone = strings.Repeat("z", 65) },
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
	valid := alertrulev1.CreateReq{Fields: alertrulev1.Fields{Name: strings.Repeat("规", 128), EventTypes: []string{"failed", "timed_out"}, Channel: "webhook", Receivers: repeatedStrings(webhook, 20), CooldownSeconds: 300}}
	if err := g.Validator().Data(valid).Run(ctx); err != nil {
		t.Fatalf("alert rule at every limit rejected: %v", err)
	}
	if err := g.Validator().Data(jobv1.DeleteReq{Ids: manyIDs(100)}).Run(ctx); err != nil {
		t.Fatalf("batch of 100 ids rejected: %v", err)
	}
	oversized := map[string]any{
		"job delete ids":       jobv1.DeleteReq{Ids: manyIDs(101)},
		"job status ids":       jobv1.StatusReq{Ids: manyIDs(101)},
		"alert delete ids":     alertrulev1.DeleteReq{Ids: manyIDs(101)},
		"agent config ids":     agentconfigurationsv1.StatusReq{Ids: manyIDs(101)},
		"job keyword":          jobv1.GetListReq{Keyword: strings.Repeat("k", 101), PageParams: jobcenterapi.PageParams{Page: 1, PageSize: 20}},
		"execution log cursor": executionv1.LogsReq{ExecutionId: 1, Cursor: strings.Repeat("c", 65), Limit: 200},
	}
	for name, mutate := range map[string]func(*alertrulev1.CreateReq){
		"name":            func(req *alertrulev1.CreateReq) { req.Name = strings.Repeat("规", 129) },
		"event types":     func(req *alertrulev1.CreateReq) { req.EventTypes = []string{"failed", "timed_out", "failed"} },
		"receiver count":  func(req *alertrulev1.CreateReq) { req.Receivers = repeatedStrings("https://example.com/hook", 21) },
		"receiver length": func(req *alertrulev1.CreateReq) { req.Receivers = []string{webhook + "x"} },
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
