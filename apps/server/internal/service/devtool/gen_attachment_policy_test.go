package devtool

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"vogo/internal/library/fieldpolicy"
)

// 生成的多附件列在列表签首项、详情签所有项。用真实的目录脚本验证两个响应路径都服从附件列的权限。
func TestGeneratedAttachmentFieldPolicy(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is required to build the field catalog")
	}
	root := filepath.Join(t.TempDir(), "apps", "server")
	for _, path := range []string{"hack/tools/field-catalog/field_catalog.py", "hack/tools/field-catalog/field-policy-labels.json",
		"manifest/sql/shared.sql", "manifest/sql/public.sql", "internal/library/listfilter/catalog.json", "internal/router/admin-openapi.json"} {
		dst := filepath.Join(root, path)
		mustMkdir(t, filepath.Dir(dst))
		copyFile(t, filepath.Join(generatorServerRoot(), path), dst)
	}
	for _, file := range renderArrayAttachmentSample(t) {
		if file.spec.Registry == fieldCatalogRegistry {
			if err := os.WriteFile(fieldCatalogRegistryPath(root), file.content, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	// 再合并树形资源，验证路径和只作导出的列与附件映射可以同时生效。
	tree, err := mergeGeneratedRegistry(generationArtifact{Registry: fieldCatalogRegistry, OutputPath: fieldCatalogRegistryPath(root)}, treeSampleData(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fieldCatalogRegistryPath(root), tree, 0600); err != nil {
		t.Fatal(err)
	}
	specPath := filepath.Join(root, "internal/router/admin-openapi.json")
	var spec map[string]json.RawMessage
	read := func(path string, dest any) {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(raw, dest); err != nil {
			t.Fatal(err)
		}
	}
	read(specPath, &spec)
	var paths map[string]json.RawMessage
	if err = json.Unmarshal(spec["paths"], &paths); err != nil {
		t.Fatal(err)
	}
	const route = "/admin/gencheck/admin_notice/"
	for action, output := range map[string]string{
		"list":   `{"properties":{"items":{"type":"array","items":{"properties":{"targetIds":{},"targetIdsUrl":{},"targetIdsName":{}}}}}}`,
		"detail": `{"properties":{"targetIds":{},"targetIdsUrls":{"type":"array","items":{"type":"string"}}}}`,
	} {
		paths[route+action] = json.RawMessage(`{"get":{"x-permission":"gencheck:admin-notice:list","responses":{"200":{"content":{"application/json":{"schema":` + output + `}}}}}}`)
	}
	const names = "keyword,order,total,version,roleId"
	props := map[string]any{}
	params := []map[string]string{}
	for _, name := range strings.Split(names, ",") {
		props[name] = map[string]any{"type": "string"}
		params = append(params, map[string]string{"name": name, "in": "query"})
	}
	schema := map[string]any{"properties": props}
	media := func(s any) any {
		return map[string]any{"content": map[string]any{"application/json": map[string]any{"schema": s}}}
	}
	for _, op := range []string{"list", "create", "update", "detail"} {
		method := "get"
		request := map[string]any{"x-permission": "gencheck:admin-notice:" + op}
		if op == "create" || op == "update" {
			method = "post"
			request["parameters"] = []map[string]string{
				{"name": "X-CSRF-Token", "in": "header"},
				{"name": "__Host-vogo-admin-session", "in": "cookie"},
			}
			request["requestBody"] = media(schema)
		} else {
			res := schema
			if op == "list" {
				res = map[string]any{"properties": map[string]any{"items": map[string]any{"type": "array", "items": schema}, "total": map[string]any{}}}
				request["parameters"] = params
			}
			request["responses"] = map[string]any{"200": media(res)}
		}
		paths["/admin/gencheck/check/"+op], err = json.Marshal(map[string]any{method: request})
		if err != nil {
			t.Fatal(err)
		}
	}
	const treeRoute = "/admin/gencheck/admin_dept/list"
	paths[treeRoute] = json.RawMessage(`{"get":{"x-permission":"gencheck:admin-dept:list","parameters":[{"name":"treeParentId","in":"query"},{"name":"nodeId","in":"query"},{"name":"excludeId","in":"query"}],"responses":{"200":{"content":{"application/json":{"schema":{"properties":{"items":{"type":"array","items":{"properties":{"name":{},"pid":{},"hasChildren":{},"treePath":{},"treeParentName":{}}}}}}}}}}}}`)
	spec["paths"], err = json.Marshal(paths)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(specPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	mustMkdir(t, filepath.Join(root, "internal/library/fieldpolicy"))
	cmd := exec.Command(python, filepath.Join(root, "hack/tools/field-catalog/field_catalog.py"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build catalog: %v\n%s", err, out)
	}
	var catalog fieldpolicy.Contract
	read(filepath.Join(root, "internal/library/fieldpolicy/catalog.json"), &catalog)
	list := catalog.Routes["GET /admin/gencheck/check/list"]
	detail := catalog.Routes["GET /admin/gencheck/check/detail"]
	edit := catalog.Routes["POST /admin/gencheck/check/update"]
	for _, name := range []string{"X-CSRF-Token", "__Host-vogo-admin-session"} {
		if edit.Inputs[name] != "" || edit.Queries[name] != "" {
			t.Errorf("authentication parameter %q must not be a business field", name)
		}
	}
	for _, key := range strings.Split(names, ",") {
		ref := "gencheck:admin-notice." + key
		if list.Outputs["items[]."+key] != ref || detail.Outputs[key] != ref || list.Queries[key] != ref || edit.Inputs[key] != ref || list.Outputs["total"] != "" {
			t.Errorf("missing generated policy for %s", key)
		}
		restrictable := false
		for _, r := range catalog.Resources {
			if r.Code == edit.Resource {
				for _, field := range r.Fields {
					if field.Code == key {
						restrictable = field.Writable && field.Output && field.FixedReason == "" && slices.Contains(field.AllowedModes, "hidden")
					}
				}
			}
		}
		if !restrictable {
			t.Errorf("%s cannot be restricted", key)
		}
	}
	treePolicy := catalog.Routes["GET "+treeRoute]
	if treePolicy.Outputs["items[].treeParentName"] != "gencheck:admin-dept.name" || treePolicy.Outputs["items[].treePath"] != "gencheck:admin-dept.name" ||
		treePolicy.Queries["treeParentId"] != "gencheck:admin-dept.pid" || len(treePolicy.Queries) != 1 {
		t.Errorf("tree title and parent visibility: %+v", treePolicy)
	}
	exportField := false
	for _, resource := range catalog.Resources {
		if resource.Code != "gencheck:admin-dept" {
			continue
		}
		for _, field := range resource.Fields {
			if field.Code == "remark" && field.Output && field.Column == "remark" {
				exportField = true
			}
		}
	}
	if !exportField {
		t.Error("export-only field missing from the permissions catalog")
	}
	for action, key := range map[string]string{"list": "items[].targetIdsUrl", "detail": "targetIdsUrls"} {
		outputs := catalog.Routes["GET "+route+action].Outputs
		if action == "list" && outputs["items[].targetIdsName"] != "gencheck:admin-notice.targetIds" {
			t.Errorf("file name is unprotected: %v", outputs)
		}
		if outputs[key] != "gencheck:admin-notice.targetIds" {
			t.Errorf("%s: attachment link is not governed by its original field: %v", action, outputs)
		}
	}
}
