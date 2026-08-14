package jobcenter

import (
	"strings"
	"testing"

	jobmodel "vogo/internal/model/jobcenter"
)

func TestValidateHandlerParamsAcceptsAgentPayloadShapes(t *testing.T) {
	valid := []struct {
		handler string
		params  map[string]any
	}{
		{"http", map[string]any{"url": "https://example.com/jobs", "method": "POST", "headers": map[string]string{"X-Trace": "ok"}, "body": "{}"}},
		{"command", map[string]any{"command": "date", "args": []string{"+%s"}, "env": map[string]string{"LANG": "C"}, "dir": "jobs/runtime"}},
		{"shell", map[string]any{"script": "echo ok", "args": []string{}, "env": map[string]string{}}},
	}
	for _, testCase := range valid {
		if err := validateHandlerParams(testCase.handler, testCase.params); err != nil {
			t.Fatalf("%s valid payload rejected: %v", testCase.handler, err)
		}
	}
}

func TestValidateHandlerParamsRejectsUnsafeOrOversizedPayloads(t *testing.T) {
	tests := []struct {
		handler string
		params  map[string]any
	}{
		{"http", map[string]any{"url": "https://example.com", "method": "TRACE"}},
		{"http", map[string]any{"url": "https://example.com", "headers": map[string]string{"Host": "internal"}}},
		{"http", map[string]any{"url": "https://example.com", "headers": map[string]string{"X-Vogo-Shard-Index": "99"}}},
		{"http", map[string]any{"url": "https://example.com", "body": strings.Repeat("x", maxHTTPBodyBytes+1)}},
		{"command", map[string]any{"command": ""}},
		{"command", map[string]any{"command": "date", "dir": "/tmp"}},
		{"command", map[string]any{"command": "date", "dir": "../escape"}},
		{"command", map[string]any{"command": "date", "env": map[string]string{"VOGO_TASK_SHARD_TOTAL": "99"}}},
		{"shell", map[string]any{"script": ""}},
		{"python", map[string]any{"script": strings.Repeat("x", maxScriptBytes+1)}},
		{"nodejs", map[string]any{"script": "ok", "unexpected": true}},
	}
	for _, testCase := range tests {
		if err := validateHandlerParams(testCase.handler, testCase.params); err == nil {
			t.Fatalf("%s unsafe payload accepted: %#v", testCase.handler, testCase.params)
		}
	}
}

func TestValidateJobSaveRejectsDuplicateDependencies(t *testing.T) {
	input := jobmodel.JobSaveInput{
		EnvironmentId: 1, Code: "daily-report", Name: "daily report",
		ScheduleType: "none", Timezone: "Asia/Shanghai", MisfirePolicy: "ignore",
		HandlerType: "http", HandlerName: "request", HandlerParams: map[string]any{"url": "https://example.com/job"},
		ShardCount: 1, MaxConcurrency: 1,
		Dependencies: []jobmodel.JobDependencyInput{
			{JobId: 42, Condition: "success"},
			{JobId: 42, Condition: "completed"},
		},
	}
	if err := validateJobSave(input); err == nil || !strings.Contains(err.Error(), "不能重复") {
		t.Fatalf("duplicate dependency must be rejected, got %v", err)
	}
}

func TestValidatePublicPayloadLimits(t *testing.T) {
	if err := validateTriggerParams(map[string]any{"trace": "ok"}); err != nil {
		t.Fatalf("small trigger params rejected: %v", err)
	}
	if err := validateTriggerParams(map[string]any{"payload": strings.Repeat("x", maxTriggerParamsBytes)}); err == nil {
		t.Fatal("oversized trigger params must be rejected")
	}
	if err := validateTriggerParams(map[string]any{"unsupported": func() {}}); err == nil {
		t.Fatal("non-serializable trigger params must be rejected")
	}

	if err := validateAgentCompletionPayload("ok", ""); err != nil {
		t.Fatalf("small completion payload rejected: %v", err)
	}
	if err := validateAgentCompletionPayload(strings.Repeat("界", maxCompletionOutputBytes/3+1), ""); err == nil {
		t.Fatal("completion output byte limit must reject multibyte overflow")
	}
	if err := validateAgentCompletionPayload("", strings.Repeat("x", maxCompletionErrorBytes+1)); err == nil {
		t.Fatal("completion error byte limit must reject overflow")
	}
}
