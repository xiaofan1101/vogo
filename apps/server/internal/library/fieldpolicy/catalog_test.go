package fieldpolicy

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestEveryAdministrativeRouteHasAnExplicitFieldBoundary(t *testing.T) {
	raw, err := os.ReadFile("../../router/admin-openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err = json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	for path, methods := range spec.Paths {
		if !strings.Contains(path, "/admin/") {
			continue
		}
		for method := range methods {
			key := strings.ToUpper(method) + " " + strings.TrimPrefix(path, "/api/v1")
			_, registered := Catalog.Routes[key]
			if !registered && Catalog.Exclusions[key] == "" {
				t.Errorf("unclassified field boundary: %s", key)
			}
		}
	}
	for key, route := range Catalog.Routes {
		if _, ok := ResourceFor(route.Resource); !ok {
			t.Errorf("%s has unknown owner", key)
		}
		for _, mapping := range []map[string]string{route.Inputs, route.Outputs, route.Queries} {
			for _, ref := range mapping {
				if _, ok := FieldFor(ref); !ok {
					t.Errorf("%s references unknown field %s", key, ref)
				}
			}
		}
	}
	for _, resource := range Catalog.Resources {
		for _, field := range resource.Fields {
			for _, ref := range field.Sources {
				if _, ok := FieldFor(ref); !ok {
					t.Errorf("%s.%s has unknown source %s", resource.Code, field.Code, ref)
				}
			}
		}
	}
}

func TestSharedReadActionsDoNotChangeRecordOwnership(t *testing.T) {
	for path, owner := range map[string]string{
		"GET /admin/agent-manager/nodes":                   "agent-manager:node",
		"GET /admin/agent-manager/certificate-authorities": "agent-manager:ca",
		"GET /admin/member/level/list":                     "member:level",
		"GET /admin/job-center/jobs/options":               "job-center:job",
		"GET /admin/job-center/alert-events":               "job-center:alert-event",
	} {
		if Catalog.Routes[path].Resource != owner {
			t.Errorf("%s must use %s policy", path, owner)
		}
	}
	p := New([]string{"agent-manager:node.name:hidden", "member:level.name:hidden"})
	for path := range map[string]bool{"GET /admin/agent-manager/nodes": true, "GET /admin/member/level/list": true} {
		value, err := Redact(p, Catalog.Routes[path], map[string]any{"items": []any{map[string]any{"id": "42", "name": "restricted"}}})
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(value)
		if strings.Contains(string(encoded), "restricted") {
			t.Error(string(encoded))
		}
	}
}

func TestRootArrayFieldsUseCanonicalBusinessKeys(t *testing.T) {
	for _, resource := range Catalog.Resources {
		for _, field := range resource.Fields {
			for _, part := range strings.Split(field.Code, ".") {
				if part == "" {
					t.Errorf("transport array produced an empty field segment: %s.%s", resource.Code, field.Code)
				}
			}
		}
	}
	route := Catalog.Routes["GET /admin/dept/list"]
	if route.Outputs["[].leaderUserId"] != "system:dept.leaderUserId" {
		t.Fatalf("list and edit use different leader fields: %v", route.Outputs)
	}
	f, ok := FieldFor("system:dept.leaderUserId")
	if !ok || !f.Output || !f.Writable || f.Column != "leader_user_id" {
		t.Fatalf("canonical leader lost its read/write contract: %+v", f)
	}
	name, ok := FieldFor("system:dept.leaderUserName")
	if !ok || !slices.Contains(name.Sources, "system:dept.leaderUserId") || !slices.Contains(name.Sources, "system:user.realName") {
		t.Fatalf("leader name must inherit the leader and user name restrictions: %+v", name)
	}
}

// 系统配置页由后端定义驱动，没有可按字段授权的列表与表单，不提供字段权限资源。
func TestSystemSettingsHaveNoFieldPermissionResource(t *testing.T) {
	if _, ok := ResourceFor("system:config"); ok {
		t.Fatal("system:config must not be a field permission resource")
	}
}

// 修复前“分片尝试”接口的输出挂在执行本身的同名字段上（job-center:execution.error 等），隐藏了执行详情里尝试的
// 错误信息和 Agent 标识，这个接口照样返回。两处返回的是同一份尝试数据，必须按同一组字段授权。
func TestShardAttemptsUseTheSameFieldsAsExecutionDetailAttempts(t *testing.T) {
	detail := Catalog.Routes["GET /admin/job-center/executions/detail"].Outputs
	attempts := Catalog.Routes["GET /admin/job-center/executions/shard-attempts"].Outputs
	if len(attempts) == 0 {
		t.Fatal("shard attempts route is missing from the field catalog")
	}
	for path, ref := range attempts {
		leaf := strings.TrimPrefix(path, "items[].")
		want := detail["attempts[]."+leaf]
		if want == "" {
			t.Errorf("%s has no counterpart in the execution detail attempts", path)
			continue
		}
		if ref != want {
			t.Errorf("%s maps to %s, want %s like the execution detail", path, ref, want)
		}
	}
}
