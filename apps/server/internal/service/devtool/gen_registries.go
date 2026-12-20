package devtool

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/service/devtool/generator"
)

// generationRegistry 是多个模块共用、由生成器按模块合并写入的登记表。
type generationRegistry string

const (
	routerRegistry generationRegistry = "router"
	// listFilterRegistry 是列表「更多筛选」的字段目录 internal/library/listfilter/catalog.json：后端 listfilter 嵌入它校验
	// filters 参数，前端 utils/complete-list-filter-fields.ts 直接 import 它。生成的模块登记一项，键是资源码。
	listFilterRegistry generationRegistry = "listfilter"
	// fieldCatalogRegistry 是字段权限目录脚本（hack/tools/field-catalog/field_catalog.py）读的生成模块清单
	// hack/tools/field-catalog/generated-resources.json：资源码 → 表名、资源名和签名地址对应的附件字段。脚本据此把生成模块的接口归到它的资源下。
	fieldCatalogRegistry generationRegistry = "field-catalog"
	// 生成模块的标题翻译键和业务权限供前端导出任务页、导出控件读取，后端以编译进来的模块登记为准。
	exportPermissionRegistry generationRegistry = "export-permissions"
)

// listFilterCatalogPath 是「更多筛选」字段目录的路径。
func listFilterCatalogPath(serverRoot string) string {
	return filepath.Join(serverRoot, "internal", "library", "listfilter", "catalog.json")
}

// fieldCatalogRegistryPath 是字段权限目录脚本读的生成模块清单的路径。
func fieldCatalogRegistryPath(serverRoot string) string {
	return filepath.Join(serverRoot, "hack", "tools", "field-catalog", "generated-resources.json")
}

func exportPermissionPath(serverRoot string) string {
	return filepath.Join(serverRoot, "internal", "service", "system", "exporttask", "generated-permissions.json")
}

// registryArtifacts 返回生成模块要合并写入的共用登记表。
func registryArtifacts(serverRoot string) []generationArtifact {
	return []generationArtifact{
		{Name: "router/generated.go", DisplayPath: filepath.Join("apps", "server", "internal", "router", "admin", "generated.go"), OutputPath: generatedRouterPath(serverRoot), Registry: routerRegistry},
		{
			Name:        "listfilter/catalog.json",
			DisplayPath: filepath.Join("apps", "server", "internal", "library", "listfilter", "catalog.json"),
			OutputPath:  listFilterCatalogPath(serverRoot),
			Registry:    listFilterRegistry,
		},
		{
			Name:        "field-catalog/generated-resources.json",
			DisplayPath: filepath.Join("apps", "server", "hack", "tools", "field-catalog", "generated-resources.json"),
			OutputPath:  fieldCatalogRegistryPath(serverRoot),
			Registry:    fieldCatalogRegistry,
		},
		{
			Name:        "exporttask/generated-permissions.json",
			DisplayPath: filepath.Join("apps", "server", "internal", "service", "system", "exporttask", "generated-permissions.json"),
			OutputPath:  exportPermissionPath(serverRoot),
			Registry:    exportPermissionRegistry,
		},
	}
}

// mergeGeneratedRegistry 返回合并了这个模块那一项的登记表，其余项和写法原样保留（两格缩进、对象逐键换行）：
//   - 「更多筛选」目录：没有这一项时追加在末尾，内容是不带别名的单表查询、带审计字段（创建人、修改人、修改时间）、
//     没有业务字段，创建时间区间由页面的 createdFrom/createdTo 提供；已有这一项时不动，保留开发者后来补的业务字段。
//   - 生成模块清单：整项替换（表注释可能已经改了），新项按资源码的字典序插入。
func mergeGeneratedRegistry(spec generationArtifact, data generator.TplData) ([]byte, error) {
	raw, err := os.ReadFile(spec.OutputPath)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	members, err := readJSONMembers(raw)
	if err != nil {
		return nil, gerror.Wrapf(err, "读取登记表 %s 失败", spec.DisplayPath)
	}
	switch spec.Registry {
	case listFilterRegistry:
		if findJSONMember(members, data.Resource) >= 0 {
			return raw, nil
		}
		entry, err := jsonObjectMember(data.Resource, []string{"alias", "audit", "sortable", "fields"}, map[string]any{
			"alias": "", "audit": true, "sortable": data.Sortable, "fields": []any{},
		})
		if err != nil {
			return nil, err
		}
		return appendJSONObjectMember(raw, entry)
	case exportPermissionRegistry:
		kind := data.ExportTaskType()
		if !data.HasExport() && findJSONMember(members, kind) == -1 {
			return nil, nil
		}
		members = removeJSONMember(members, []string{kind})
		if data.HasExport() {
			registration, err := encodeJSONValue(map[string]any{
				"permissions": []string{data.Resource + ":list", data.Resource + ":export"},
				"titleKey":    generator.WebTitleKey(data),
			})
			if err != nil {
				return nil, err
			}
			members, err = insertJSONMember(members, []string{kind}, registration)
			if err != nil {
				return nil, err
			}
		}
		return encodeJSONMembers(members), nil
	case fieldCatalogRegistry:
		name, nameEn := generator.ResourceNames(data)
		// URL 和文件名必须跟随原附件字段的查看权限。用响应路径区分列表首项、详情全量与同名普通列。
		urls := map[string]string{}
		for _, col := range data.ItemColumns {
			if col.IsAttachment() {
				urls["items[]."+col.TsName+"Url"] = col.TsName
				urls["items[]."+col.TsName+"Name"] = col.TsName
			}
		}
		for _, col := range data.EditColumns {
			if col.IsAttachment() {
				urls[col.TsName+col.DetailURLSuffix()] = col.TsName
			}
		}
		var exportFields []string
		for _, col := range data.ExportColumns() {
			exportFields = append(exportFields, col.TsName)
		}
		// 物理列名不能由驼峰反推，例如 line_2 和 line2 对应同一个字段名。
		columns := make(map[string]string, len(data.AllColumns))
		for _, col := range data.AllColumns {
			columns[col.TsName] = col.Name
		}
		queries := map[string]string{"createdFrom": "createdAt", "createdTo": "createdAt"}
		for _, q := range data.QueryFields {
			if q.Range {
				queries[q.FromParam], queries[q.ToParam] = q.Col.TsName, q.Col.TsName
			} else {
				queries[q.Param] = q.Col.TsName
			}
		}
		keys := []string{"name", "nameEn", "table", "attachmentUrls", "queryFields", "columns"}
		values := map[string]any{"name": name, "nameEn": nameEn, "table": data.Table, "attachmentUrls": urls, "queryFields": queries, "columns": columns}
		if data.HasExport() {
			keys = append(keys, "exportFields")
			values["exportFields"] = exportFields
		}
		if data.IsTree() {
			keys = append(keys, "treeTitle", "treePid")
			values["treeTitle"], values["treePid"] = data.TreeTitle().TsName, data.TreePID().TsName
		}
		entry, err := jsonObjectMember(data.Resource, keys, values)
		if err != nil {
			return nil, err
		}
		members = removeJSONMember(members, []string{data.Resource})
		position := len(members)
		for index, member := range members {
			if member.key > entry.key {
				position = index
				break
			}
		}
		result := make([]jsonMember, 0, len(members)+1)
		result = append(result, members[:position]...)
		result = append(result, entry)
		return encodeJSONMembers(append(result, members[position:]...)), nil
	}
	return nil, gerror.Newf("未知的登记表 %s", spec.Registry)
}

// appendJSONObjectMember 把一项追加到顶层对象的末尾，文件里已有的内容一个字节都不改（目录里有手写的空行分组）；
// 文件为空时写出只有这一项的对象。
func appendJSONObjectMember(raw []byte, member jsonMember) ([]byte, error) {
	trimmed := bytes.TrimRight(raw, " \t\r\n")
	if len(trimmed) == 0 {
		return encodeJSONMembers([]jsonMember{member}), nil
	}
	if trimmed[len(trimmed)-1] != '}' {
		return nil, gerror.New("登记表不是 JSON 对象")
	}
	body := bytes.TrimRight(trimmed[:len(trimmed)-1], " \t\r\n")
	key, err := encodeJSONString(member.key)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.Write(body)
	if !bytes.HasSuffix(body, []byte("{")) {
		out.WriteString(",")
	}
	out.WriteString("\n  " + key + ": ")
	writeJSONObject(&out, member.members, "  ")
	out.WriteString("\n}\n")
	if !json.Valid(out.Bytes()) {
		return nil, gerror.Newf("登记表追加 %s 后不是合法的 JSON", member.key)
	}
	return out.Bytes(), nil
}

// findJSONMember 返回同一层里键为 key 的项的位置，没有时返回 -1。
func findJSONMember(members []jsonMember, key string) int {
	for index, member := range members {
		if member.key == key {
			return index
		}
	}
	return -1
}

// jsonObjectMember 返回键为 key 的对象项，属性按 order 的顺序写出。
func jsonObjectMember(key string, order []string, values map[string]any) (jsonMember, error) {
	children := make([]jsonMember, 0, len(order))
	for _, name := range order {
		encoded, err := encodeJSONValue(values[name])
		if err != nil {
			return jsonMember{}, err
		}
		children = append(children, jsonMember{key: name, raw: encoded})
	}
	return jsonMember{key: key, members: children, isObject: true}, nil
}

// encodeJSONValue 按登记表的写法写出一个值：字符串不转义 HTML 字符。
func encodeJSONValue(value any) (json.RawMessage, error) {
	if text, ok := value.(string); ok {
		encoded, err := encodeJSONString(text)
		return json.RawMessage(encoded), err
	}
	encoded, err := json.Marshal(value)
	return encoded, err
}
