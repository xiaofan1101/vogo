package apisweep

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
)

// maxHarvested 是每个键最多记几个值：够挑一个能用的，又不让列表接口的几百行把内存撑大。
const maxHarvested = 8

// harvest 记下接口响应里出现过的编号和行，后面的接口按字段名和模块前缀从这里取参数，和前端先查列表再点详情一样。
//   - fields：字段名 → 出现过的值（全局），例如 deptId → 部门编号；
//   - ids：模块前缀 → 这个模块列表里行的 id，例如 /admin/user → 用户编号；
//   - rows：模块前缀 → 这个模块列表里的整行，编辑接口拿它当请求体（改回原值，不破坏数据）；
//   - objects：接口路径 → 读接口返回的整个对象，同路径的保存接口拿它当请求体。
type harvest struct {
	mu      sync.Mutex
	fields  map[string][]any
	ids     map[string][]any
	rows    map[string][]map[string]any
	objects map[string]map[string]any
}

func newHarvest() *harvest {
	return &harvest{fields: map[string][]any{}, ids: map[string][]any{}, rows: map[string][]map[string]any{},
		objects: map[string]map[string]any{}}
}

// notHarvested 是返回字段权限、权限码的接口：它们的键是字段名、值是「可编辑」「只读」，不是编号。
var notHarvested = []string{"/admin/auth/field-access", "/admin/auth/codes"}

// notIDValues 是字段权限这类取值，长得像编号字段但不是编号。
var notIDValues = map[string]bool{"editable": true, "readonly": true, "hidden": true, "none": true}

// collect 记下一个成功响应的 data。
func (h *harvest) collect(path string, data any) {
	for _, skip := range notHarvested {
		if strings.HasSuffix(path, skip) {
			return
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	prefix := modulePrefixOf(path)
	if obj, ok := data.(map[string]any); ok {
		h.objects[strings.TrimPrefix(path, apiPrefix)] = obj
	}
	h.walk(prefix, data, 0)
	// 列表接口的路径不以 /list 结尾时（如 /admin/job-center/jobs），它的详情、删除接口的模块前缀就是这个路径。
	h.walk(strings.TrimPrefix(path, apiPrefix), data, 0)
}

func (h *harvest) walk(prefix string, v any, depth int) {
	const maxDepth = 6
	if depth > maxDepth {
		return
	}
	switch t := v.(type) {
	case map[string]any:
		// 编号为 0 或空表示还没有这条记录（空白角色、没配置的渠道），不能拿去当参数。
		if id, ok := t["id"]; ok && isScalar(id) && !isZero(id) {
			h.ids[prefix] = appendLimited(h.ids[prefix], id)
			if len(h.rows[prefix]) < maxHarvested {
				h.rows[prefix] = append(h.rows[prefix], t)
			}
		}
		for name, value := range t {
			if isScalar(value) && isIDField(name) && !isZero(value) && !notIDValues[fmt.Sprint(value)] {
				h.fields[prefix+"|"+name] = appendLimited(h.fields[prefix+"|"+name], value)
				if isNumeric(value) {
					h.fields[name] = appendLimited(h.fields[name], value)
				}
			}
			h.walk(prefix, value, depth+1)
		}
	case []any:
		for _, item := range t {
			h.walk(prefix, item, depth+1)
		}
	}
}

// protectedValues 是巡检自己的登录账号和两个租户：写和删的接口不拿它们当参数，免得把自己停用、删掉。
var protectedValues = map[string]bool{
	"1": true, "9000000000106000001": true, "9000000000201000001": true, testTenant: true, platformTenant: true,
}

// idFor 给参数 name 找一个出现过的值：先找同名字段，再找名字对得上的模块的行编号。writing 为 true 时
// 跳过 protectedValues，并优先取最后记下的值（多半是巡检刚新建的那一行）。
func (h *harvest) idFor(prefix, name string, writing bool) (any, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if name == "id" || name == "ids" {
		for p := prefix; p != ""; p = parentPrefix(p) {
			if v, ok := pick(h.ids[p], writing); ok {
				return v, true
			}
		}
		return nil, false
	}
	single := strings.TrimSuffix(name, "s")
	// 同模块响应里的同名字段最可信；别的模块的只取数字编号（像 userId 这种名字在会员和员工里指的不是一个东西）。
	for p := prefix; p != ""; p = parentPrefix(p) {
		for _, candidate := range []string{name, single} {
			if v, ok := pick(h.fields[p+"|"+candidate], writing); ok {
				return v, true
			}
		}
	}
	for _, candidate := range []string{name, single} {
		if v, ok := pick(h.fields[candidate], writing); ok {
			return v, true
		}
	}
	base := kebab(strings.TrimSuffix(single, "Id"))
	if base == "" {
		return nil, false
	}
	best := ""
	for p := range h.ids {
		if (strings.HasSuffix(p, "/"+base) || strings.HasSuffix(p, "-"+base)) && (best == "" || len(p) < len(best)) {
			best = p
		}
	}
	return pick(h.ids[best], writing)
}

func pick(values []any, writing bool) (any, bool) {
	if !writing {
		if len(values) == 0 {
			return nil, false
		}
		return values[0], true
	}
	for i := len(values) - 1; i >= 0; i-- {
		if !protectedValues[fmt.Sprint(values[i])] {
			return values[i], true
		}
	}
	return nil, false
}

// rowFor 返回模块前缀下列表里的一行（拷贝），没有时返回 nil。
func (h *harvest) rowFor(prefix string) map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	for p := prefix; p != ""; p = parentPrefix(p) {
		if rows := h.rows[p]; len(rows) > 0 {
			return copyMap(rows[0])
		}
	}
	return nil
}

// objectFor 返回同一路径的读接口返回的对象（拷贝）。
func (h *harvest) objectFor(path string) map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	if obj := h.objects[strings.TrimPrefix(path, apiPrefix)]; obj != nil {
		return copyMap(obj)
	}
	return nil
}

// parentPrefix 往上一级找编号，只到模块这一级（/admin/user），不退到 /admin：那里是别的模块混在一起的编号。
func parentPrefix(p string) string {
	const minSegments = 3
	i := strings.LastIndex(p, "/")
	if i <= 0 || strings.Count(p[:i], "/") < minSegments-1 {
		return ""
	}
	return p[:i]
}

func isIDField(name string) bool {
	return name == "id" || strings.HasSuffix(name, "Id") || strings.HasSuffix(name, "Key") || name == "code" ||
		strings.HasSuffix(name, "Code") || name == "tenantId"
}

// isNumeric 判断值是不是数字编号（数字，或全是数字的字符串）。
func isNumeric(v any) bool {
	switch t := v.(type) {
	case json.Number:
		return true
	case string:
		if t == "" {
			return false
		}
		for _, r := range t {
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	}
	return false
}

func isScalar(v any) bool {
	switch v.(type) {
	case string, json.Number, bool:
		return true
	}
	return false
}

func isZero(v any) bool {
	switch t := v.(type) {
	case string:
		return t == "" || t == "0"
	case json.Number:
		return t.String() == "0"
	}
	return false
}

func appendLimited(list []any, v any) []any {
	if slices.Contains(list, v) {
		return list
	}
	if len(list) >= maxHarvested {
		// 保留最早的一个（读接口用）和最近的几个（写、删接口用）。
		list = append(list[:1], list[2:]...)
	}
	return append(list, v)
}

// kebab 把 storageConfig 变成 storage-config，和路径里的写法对上。
func kebab(s string) string {
	var b strings.Builder
	for i, r := range s {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('-')
			}
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

func copyMap(m map[string]any) map[string]any {
	return maps.Clone(m)
}

func TestHarvestNeverOffersZeroAsAnID(t *testing.T) {
	h := newHarvest()
	h.collect("/api/v1/admin/role/workspace", map[string]any{"role": map[string]any{"id": "0"}})
	if id, ok := h.idFor("/admin/role", "ids", false); ok {
		t.Fatalf("offered %v as a role id", id)
	}
}
