package jobcenter

import (
	"strings"
	"testing"

	"vogo-agent-scriptspec"

	jobmodel "vogo/internal/model/jobcenter"
)

func TestValidateHandlerParamsAcceptsTheThreeTaskTypes(t *testing.T) {
	valid := []struct {
		handler string
		params  map[string]any
		secrets []string
	}{
		{"http", map[string]any{"url": "https://example.com/jobs", "method": "POST", "headers": map[string]string{"X-Trace": "ok"}, "body": "{}"}, []string{"Authorization"}},
		{"python", map[string]any{"script": "example_echo", "params": map[string]any{"message": "hi"}}, []string{"password"}},
		{"go", map[string]any{"script": "example_echo"}, nil},
	}
	for _, testCase := range valid {
		if err := validateHandlerParams(testCase.handler, testCase.params, testCase.secrets); err != nil {
			t.Fatalf("%s valid payload rejected: %v", testCase.handler, err)
		}
	}
}

// Server 不能下发命令或代码：脚本任务只能填内置脚本的名称和参数，命令、脚本源码、参数列表、环境变量、工作目录一律拒绝。
func TestValidateHandlerParamsRejectsCommandsCodeAndUnsafePayloads(t *testing.T) {
	tests := []struct {
		handler string
		params  map[string]any
		secrets []string
	}{
		{"http", map[string]any{"url": "https://example.com", "method": "TRACE"}, nil},
		{"http", map[string]any{"url": "https://example.com", "headers": map[string]string{"Host": "internal"}}, nil},
		{"http", map[string]any{"url": "https://example.com", "headers": map[string]string{"X-Vogo-Shard-Index": "99"}}, nil},
		{"http", map[string]any{"url": "https://example.com", "body": strings.Repeat("x", maxHTTPBodyBytes+1)}, nil},
		{"http", map[string]any{"url": "https://example.com", "headers": map[string]string{"authorization": "x"}}, []string{"Authorization"}},
		{"http", map[string]any{"url": "https://example.com", "secretHeaders": []string{"Authorization"}}, nil},
		{"python", map[string]any{"script": "print(1)"}, nil},
		{"python", map[string]any{"script": "../example_echo"}, nil},
		{"python", map[string]any{"script": "example_echo", "args": []string{"-c"}}, nil},
		{"python", map[string]any{"script": "example_echo", "env": map[string]string{"PYTHONPATH": "/tmp"}}, nil},
		{"go", map[string]any{"script": "example_echo", "dir": "/tmp"}, nil},
		{"go", map[string]any{"script": "example_echo", "params": map[string]any{"password": "x"}}, []string{"password"}},
		{"go", map[string]any{"script": "example_echo"}, []string{"password", "password"}},
		{"go", map[string]any{"script": "example_echo"}, []string{"Bad-Name"}},
		{"command", map[string]any{"command": "date"}, nil},
		{"shell", map[string]any{"script": "echo ok"}, nil},
		{"nodejs", map[string]any{"script": "ok"}, nil},
	}
	for _, testCase := range tests {
		if err := validateHandlerParams(testCase.handler, testCase.params, testCase.secrets); err == nil {
			t.Fatalf("%s unsafe payload accepted: %#v secrets=%v", testCase.handler, testCase.params, testCase.secrets)
		}
	}
}

func TestResolveSecretValuesKeepsStoredValuesOnlyForListedNames(t *testing.T) {
	newValue := "new"
	stored := map[string]string{"password": "old", "token": "dropped"}
	got, err := resolveSecretValues([]jobmodel.JobSecretParamInput{{Name: "password"}, {Name: "api_key", Value: &newValue}}, stored, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["password"] != "old" || got["api_key"] != "new" {
		t.Fatalf("unexpected secret values: %#v", got)
	}
	empty := ""
	for _, inputs := range [][]jobmodel.JobSecretParamInput{{{Name: "missing"}}, {{Name: "password", Value: &empty}}} {
		if _, err := resolveSecretValues(inputs, stored, true); err == nil {
			t.Fatalf("a secret without a value was accepted: %#v", inputs)
		}
	}
	if _, err := resolveSecretValues([]jobmodel.JobSecretParamInput{{Name: "password"}}, stored, false); err == nil {
		t.Fatal("a saved secret was reused after its destination changed")
	}
	if got, err := resolveSecretValues([]jobmodel.JobSecretParamInput{{Name: "password", Value: &newValue}}, stored, false); err != nil || got["password"] != "new" {
		t.Fatalf("a re-entered secret must be accepted after the destination changed: %#v %v", got, err)
	}
}

// 已保存的加密参数绑定在去向上：换主机、协议、端口、脚本、脚本参数、任务类型、运行环境或 Agent 标签选择器都算变了，
// 只改 HTTP 路径、查询参数不算。修复前改了请求地址或脚本参数仍能沿用已保存的密码，有编辑权限但不知道密钥的人能把它发给自己。
func TestSecretDestinationCoversEverythingThatDecidesWhereSecretsGo(t *testing.T) {
	selector := map[string]string{"region": "east"}
	httpAt := func(address string) string {
		return secretDestination("http", 1, selector, map[string]any{"url": address, "secretHeaders": []any{"Authorization"}})
	}
	base := httpAt("https://api.example.com/v1/jobs")
	if httpAt("https://API.example.com/v2?x=1") != base {
		t.Fatal("a path or query change on the same host must keep saved secrets usable")
	}
	for _, changed := range []string{
		httpAt("https://attacker.example/v1/jobs"), httpAt("http://api.example.com/v1/jobs"), httpAt("https://api.example.com:8443/v1/jobs"),
		secretDestination("http", 2, selector, map[string]any{"url": "https://api.example.com/v1/jobs"}),
		secretDestination("http", 1, map[string]string{"region": "west"}, map[string]any{"url": "https://api.example.com/v1/jobs"}),
	} {
		if changed == base {
			t.Fatalf("destination %s must not reuse saved secrets", changed)
		}
	}
	scriptWith := func(script string, params map[string]any) string {
		return secretDestination("python", 1, nil, map[string]any{"script": script, "params": params, "secretParams": []any{"password"}})
	}
	script := scriptWith("example_echo", map[string]any{"host": "kafka.internal", "repeat": float64(2)})
	if scriptWith("example_echo", map[string]any{"repeat": float64(2), "host": "kafka.internal"}) != script {
		t.Fatal("the same params in another order must keep saved secrets usable")
	}
	for _, changed := range []string{
		scriptWith("other", map[string]any{"host": "kafka.internal", "repeat": float64(2)}),
		scriptWith("example_echo", map[string]any{"host": "attacker.example", "repeat": float64(2)}),
		secretDestination("go", 1, nil, map[string]any{"script": "example_echo", "params": map[string]any{"host": "kafka.internal", "repeat": float64(2)}}),
	} {
		if changed == script {
			t.Fatalf("destination %s must not reuse saved secrets", changed)
		}
	}
}

func TestScriptParamsAreCheckedAgainstTheReportedDescription(t *testing.T) {
	maxRepeat := 10.0
	spec := scriptspec.Spec{Type: "python", Name: "example_echo", Digest: strings.Repeat("a", 64), Params: []scriptspec.Param{
		{Name: "message", Type: "string", Required: true},
		{Name: "repeat", Type: "integer", Max: &maxRepeat},
		{Name: "password", Type: "string"},
		{Name: "fail", Type: "boolean"},
	}}
	if err := validateScriptParams(spec, map[string]any{"message": "hi", "repeat": float64(3)}, map[string]string{"password": "x"}); err != nil {
		t.Fatalf("valid params rejected: %v", err)
	}
	for name, testCase := range map[string]struct {
		plain   map[string]any
		secrets map[string]string
	}{
		"missing required":    {map[string]any{}, nil},
		"undeclared":          {map[string]any{"message": "hi", "shell": "id"}, nil},
		"out of range":        {map[string]any{"message": "hi", "repeat": float64(11)}, nil},
		"secret not string":   {map[string]any{"message": "hi"}, map[string]string{"fail": "true"}},
		"secret undeclared":   {map[string]any{"message": "hi"}, map[string]string{"token": "x"}},
		"fraction as integer": {map[string]any{"message": "hi", "repeat": 1.5}, nil},
	} {
		if err := validateScriptParams(spec, testCase.plain, testCase.secrets); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
}

func TestValidateJobSaveRejectsDuplicateDependencies(t *testing.T) {
	input := jobmodel.JobCreateInput{
		EnvironmentId: 1, Code: "daily-report", Name: "daily report",
		ScheduleType: "none", Timezone: "Asia/Shanghai", MisfirePolicy: "ignore",
		HandlerType: "http", HandlerParams: map[string]any{"url": "https://example.com/job"},
		ShardCount: 1, MaxConcurrency: 1,
		Dependencies: []jobmodel.JobDependencyInput{
			{JobId: 42, Condition: "success"},
			{JobId: 42, Condition: "completed"},
		},
	}
	if err := validateJobInput(input); err == nil || !strings.Contains(err.Error(), "不能重复") {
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
