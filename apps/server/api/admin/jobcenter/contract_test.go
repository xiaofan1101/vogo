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
		{ExecutorGroupListReq{}, "/executor-groups", "get"},
		{ExecutorGroupOptionsReq{}, "/executor-groups/options", "get"},
		{ExecutorGroupSaveReq{}, "/executor-groups/save", "post"},
		{ExecutorGroupDeleteReq{}, "/executor-groups/delete", "post"},
		{ExecutorGroupStatusReq{}, "/executor-groups/status", "post"},
		{AgentListReq{}, "/agents", "get"},
		{AgentCredentialReq{}, "/agents/credential", "post"},
		{AgentStatusReq{}, "/agents/status", "post"},
		{AgentDrainReq{}, "/agents/drain", "post"},
		{JobListReq{}, "/jobs", "get"},
		{JobOptionsReq{}, "/jobs/options", "get"},
		{JobDetailReq{}, "/jobs/detail", "get"},
		{JobSaveReq{}, "/jobs/save", "post"},
		{JobDeleteReq{}, "/jobs/delete", "post"},
		{JobStatusReq{}, "/jobs/status", "post"},
		{JobTriggerReq{}, "/jobs/trigger", "post"},
		{JobAPICredentialReq{}, "/jobs/api-credential", "post"},
		{ExecutionListReq{}, "/executions", "get"},
		{ExecutionDetailReq{}, "/executions/detail", "get"},
		{ExecutionCancelReq{}, "/executions/cancel", "post"},
		{ExecutionRetryReq{}, "/executions/retry", "post"},
		{ExecutionLogsReq{}, "/executions/logs", "get"},
		{AlertRuleListReq{}, "/alert-rules", "get"},
		{AlertRuleSaveReq{}, "/alert-rules/save", "post"},
		{AlertRuleDeleteReq{}, "/alert-rules/delete", "post"},
		{AlertRuleStatusReq{}, "/alert-rules/status", "post"},
		{AlertEventListReq{}, "/alert-events", "get"},
		{AlertEventRetryReq{}, "/alert-events/retry", "post"},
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

func TestAgentCredentialFieldsMatchDatabaseBounds(t *testing.T) {
	for _, fieldName := range []string{"AgentId", "Name"} {
		field, ok := reflect.TypeOf(AgentCredentialReq{}).FieldByName(fieldName)
		if !ok || !strings.Contains(field.Tag.Get("v"), "length:0,128") {
			t.Fatalf("AgentCredentialReq.%s must match varchar(128): %s", fieldName, field.Tag.Get("v"))
		}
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
		{ExecutorGroupItem{}, []string{"Id"}},
		{AgentItem{}, []string{"Id", "GroupId"}},
		{JobItem{}, []string{"Id", "GroupId"}},
		{JobOption{}, []string{"Id"}},
		{JobDetailRes{}, []string{"Id", "GroupId"}},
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
		{ExecutorGroupSaveReq{}, "Enabled"},
		{ExecutorGroupSaveReq{}, "TrustedExecution"},
		{AgentStatusReq{}, "Enabled"},
		{AgentDrainReq{}, "Draining"},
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
