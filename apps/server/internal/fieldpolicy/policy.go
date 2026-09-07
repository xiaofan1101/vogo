// Package fieldpolicy holds the versioned, server-owned field contract. Database
// ownership, action permissions and row scope remain the business service's job.
package fieldpolicy

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/util/gconv"
	"vogo/internal/consts"
)

//go:embed catalog.json
var catalogJSON []byte

type Field struct {
	Code         string   `json:"code"`
	Name         string   `json:"name"`
	NameEn       string   `json:"nameEn"`
	Column       string   `json:"column"`
	ColumnPath   []string `json:"columnPath,omitempty"`
	Group        string   `json:"group"`
	Sensitive    bool     `json:"sensitive"`
	DefaultMode  string   `json:"defaultMode"`
	AllowedModes []string `json:"allowedModes"`
	FixedReason  string   `json:"fixedReason"`
	Output       bool     `json:"output"`
	Writable     bool     `json:"writable"`
	Sources      []string `json:"sources,omitempty"`
}
type Resource struct {
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	NameEn      string   `json:"nameEn"`
	Module      string   `json:"module"`
	Table       string   `json:"table"`
	Schema      string   `json:"schema"`
	HasTenant   bool     `json:"hasTenant"`
	ReadOnly    bool     `json:"readOnly"`
	Fields      []Field  `json:"fields"`
	Permissions []string `json:"permissions"`
}
type Route struct {
	Resource  string            `json:"resource"`
	Inputs    map[string]string `json:"inputs"`
	Queries   map[string]string `json:"queries"`
	Outputs   map[string]string `json:"outputs"`
	RecordKey string            `json:"recordKey"`
	Operation string            `json:"operation"`
}
type Contract struct {
	Resources    []Resource        `json:"resources"`
	Routes       map[string]Route  `json:"routes"`
	Exclusions   map[string]string `json:"exclusions"`
	FilterOwners map[string]string `json:"filterOwners"`
	FieldAliases map[string]string `json:"fieldAliases"`
}

var Catalog = func() Contract {
	var v Contract
	if err := json.Unmarshal(catalogJSON, &v); err != nil {
		panic(err)
	}
	return v
}()
var resources, fields = func() (map[string]Resource, map[string]Field) {
	r, f := map[string]Resource{}, map[string]Field{}
	for _, resource := range Catalog.Resources {
		r[resource.Code] = resource
		for _, field := range resource.Fields {
			f[resource.Code+"."+field.Code] = field
		}
	}
	return r, f
}()

func ResourceFor(code string) (Resource, bool) { r, ok := resources[code]; return r, ok }
func canonicalFieldRef(ref string) string {
	if canonical := Catalog.FieldAliases[ref]; canonical != "" {
		return canonical
	}
	return ref
}
func FieldFor(ref string) (Field, bool) { f, ok := fields[canonicalFieldRef(ref)]; return f, ok }
func DefaultMode(resource, field string) string {
	if f, ok := FieldFor(resource + "." + field); ok {
		return f.DefaultMode
	}
	return "editable"
}
func Denied() error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "当前角色无权访问或修改所选字段")
}
func Validate(codes []string) error {
	seen := map[string]bool{}
	for _, code := range codes {
		if code == "*" {
			continue
		}
		at := strings.LastIndexByte(code, ':')
		if at < 0 {
			return Denied()
		}
		ref, mode := code[:at], code[at+1:]
		f, ok := FieldFor(ref)
		if !ok || seen[ref] || !slices.Contains(f.AllowedModes, mode) {
			return Denied()
		}
		seen[ref] = true
	}
	return nil
}

type Policy map[string]string

// NormalizeCodes folds registered legacy array projections into their business
// fields. Explicit restrictions win over less restrictive aliases in any order.
// Keep unknown codes for validation instead of silently discarding them.
func NormalizeCodes(codes []string) []string {
	if codes == nil {
		return nil
	}
	result := make([]string, 0, len(codes))
	for _, code := range codes {
		if code != "*" && strings.LastIndexByte(code, ':') < 0 {
			result = append(result, code)
		}
	}
	for ref, mode := range New(codes) {
		if ref == "*" {
			result = append(result, ref)
		} else {
			result = append(result, ref+":"+mode)
		}
	}
	slices.Sort(result)
	return result
}

func New(codes []string) Policy {
	p := Policy{}
	for _, code := range codes {
		if code == "*" {
			p["*"] = "editable"
			continue
		}
		at := strings.LastIndexByte(code, ':')
		if at < 0 {
			continue
		}
		ref, mode := canonicalFieldRef(code[:at]), code[at+1:]
		old := p[ref]
		if old == "hidden" || old == "readonly" && mode == "editable" {
			continue
		}
		p[ref] = mode
	}
	return p
}
func (p Policy) Mode(resource, field string) string {
	if p["*"] == "editable" {
		return "editable"
	}
	if mode := p[canonicalFieldRef(resource+"."+field)]; mode != "" {
		return mode
	}
	return DefaultMode(resource, field)
}
func (p Policy) CanView(resource, field string) bool {
	return p.canView(resource+"."+field, map[string]bool{})
}
func (p Policy) canView(ref string, visiting map[string]bool) bool {
	ref = canonicalFieldRef(ref)
	if p["*"] == "editable" {
		return true
	}
	if visiting[ref] {
		return true
	}
	visiting[ref] = true
	at := strings.IndexByte(ref, '.')
	if at < 0 {
		return false
	}
	f, ok := fields[ref]
	if !ok {
		return true
	}
	if f.FixedReason != "" {
		return true
	}
	if p.Mode(ref[:at], ref[at+1:]) == "hidden" {
		return false
	}
	for _, source := range f.Sources {
		if !p.canView(source, visiting) {
			return false
		}
	}
	return true
}
func (p Policy) CanEdit(resource, field string) bool {
	f, ok := FieldFor(resource + "." + field)
	if ok && f.FixedReason != "" {
		return true
	} // Dedicated authority/protocol actions retain their own validation.
	if !p.CanView(resource, field) || p.Mode(resource, field) != "editable" || (ok && !slices.Contains(f.AllowedModes, "editable")) {
		return false
	}
	for _, ref := range f.Sources {
		i := strings.IndexByte(ref, '.')
		source, exists := fields[ref]
		// Read-only projections (names, audit timestamps, calculated values)
		// do not make the underlying editable business value read-only by default.
		if i > 0 && exists && source.Writable && p.Mode(ref[:i], ref[i+1:]) != "editable" {
			return false
		}
	}
	return true
}
func (p Policy) Visible(ref string) bool {
	at := strings.IndexByte(ref, '.')
	return at >= 0 && p.CanView(ref[:at], ref[at+1:])
}
func (p Policy) AnyHidden(resource string) bool {
	for _, f := range resources[resource].Fields {
		if f.Output && f.FixedReason == "" && !p.CanView(resource, f.Code) {
			return true
		}
	}
	return false
}
func (p Policy) AnyHiddenData() bool {
	for r := range resources {
		if p.AnyHidden(r) {
			return true
		}
	}
	return false
}

type state struct {
	Policy   Policy
	Resource string
}
type contextKey struct{}

func With(ctx context.Context, p Policy, resource string) context.Context {
	return context.WithValue(ctx, contextKey{}, state{p, resource})
}
func Current(ctx context.Context) (Policy, string, bool) {
	s, ok := ctx.Value(contextKey{}).(state)
	return s.Policy, s.Resource, ok
}
func CanView(ctx context.Context, resource, field string) bool {
	p, _, ok := Current(ctx)
	return !ok || p.CanView(resource, field)
}
func CanEdit(ctx context.Context, resource, field string) bool {
	p, _, ok := Current(ctx)
	return !ok || p.CanEdit(resource, field)
}

// KeywordSQL operates only on developer-owned keyword predicates. Hidden
// operands become NULL while bind placeholders and the remaining OR branches
// stay intact. It is not installed as a database hook or applied to mutations.
var keywordOperand = regexp.MustCompile(`(?i)\b([a-z_][a-z0-9_]*\.)?([a-z_][a-z0-9_]*)\s+ILIKE\b`)

func KeywordSQL(ctx context.Context, sql string) string {
	p, resource, ok := Current(ctx)
	if !ok {
		return sql
	}
	return keywordOperand.ReplaceAllStringFunc(sql, func(part string) string {
		match := keywordOperand.FindStringSubmatch(part)
		column := match[2]
		for _, f := range resources[resource].Fields {
			if f.Column == column && !p.CanView(resource, f.Code) {
				return "NULL ILIKE"
			}
		}
		return part
	})
}

// Equivalent compares API and stored representations without float conversion;
// in particular bigint IDs and decimal strings keep their precision.
func Equivalent(a, b any) bool {
	if reflect.DeepEqual(a, b) {
		return true
	}
	norm := func(v any) string {
		if v == nil {
			return ""
		}
		rv := reflect.ValueOf(v)
		if rv.Kind() == reflect.Ptr && rv.IsNil() {
			return ""
		}
		if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
			parts := []string{}
			for i := 0; i < rv.Len(); i++ {
				parts = append(parts, gconv.String(rv.Index(i).Interface()))
			}
			return strings.Join(parts, ",")
		}
		return gconv.String(v)
	}
	x, y := norm(a), norm(b)
	if x == y {
		return true
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05-07", "2006-01-02 15:04:05-07:00", "2006-01-02 15:04:05"} {
		if ta, e := time.Parse(layout, x); e == nil {
			for _, lb := range []string{time.RFC3339Nano, "2006-01-02 15:04:05-07", "2006-01-02 15:04:05-07:00", "2006-01-02 15:04:05"} {
				if tb, err := time.Parse(lb, y); err == nil && ta.Equal(tb) {
					return true
				}
			}
		}
	}
	return false
}

func Redact(p Policy, route Route, value any) (any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var result any
	if err = dec.Decode(&result); err != nil {
		return nil, err
	}
	for path, ref := range route.Outputs {
		if !p.Visible(ref) {
			removePath(result, strings.Split(path, "."))
		}
	}
	if strings.HasPrefix(route.Resource, "monitor:") || route.Resource == "platform:audit" {
		pruneAuditBodies(result, p.AnyHiddenData())
	}
	if route.Resource == "system:export-task" {
		pruneExportQueries(result, p)
	}
	if route.Resource == "tenant:backup" && p.AnyHiddenData() {
		removePath(result, []string{"items[]", "url"})
		removePath(result, []string{"items[]", "path"})
	}
	return result, nil
}
func removePath(value any, path []string) {
	if len(path) == 0 {
		return
	}
	if rows, ok := value.([]any); ok {
		for _, row := range rows {
			removePath(row, path)
		}
		return
	}
	row, ok := value.(map[string]any)
	if !ok {
		return
	}
	key := strings.TrimSuffix(path[0], "[]")
	if key == "" {
		removePath(value, path[1:])
		return
	}
	if len(path) == 1 {
		delete(row, key)
		if children, ok := row["children"].([]any); ok {
			for _, child := range children {
				removePath(child, path)
			}
		}
		return
	}
	removePath(row[key], path[1:])
}
func ValidateQueries(p Policy, route Route, params map[string]any) error {
	for key, ref := range route.Queries {
		if value, ok := params[key]; ok && value != nil && gconv.String(value) != "" && !p.Visible(ref) {
			return Denied()
		}
	}
	for _, key := range []string{"sortBy", "orderBy", "sortField"} {
		if value := gconv.String(params[key]); value != "" && !p.CanView(route.Resource, value) {
			return Denied()
		}
	}
	return nil
}
func ValidateChanged(p Policy, ref string, submitted, stored any) error {
	at := strings.IndexByte(ref, '.')
	if at < 0 {
		return fmt.Errorf("invalid field contract")
	}
	if !p.CanEdit(ref[:at], ref[at+1:]) && !Equivalent(submitted, stored) {
		return Denied()
	}
	return nil
}

func pruneAuditBodies(value any, restricted bool) {
	if !restricted {
		return
	}
	switch v := value.(type) {
	case []any:
		for _, row := range v {
			pruneAuditBodies(row, true)
		}
	case map[string]any:
		for key, child := range v {
			switch key {
			case "requestBody", "responseBody", "beforeData", "afterData":
				delete(v, key)
			default:
				pruneAuditBodies(child, true)
			}
		}
	}
}
func pruneExportQueries(value any, p Policy) {
	switch v := value.(type) {
	case []any:
		for _, row := range v {
			pruneExportQueries(row, p)
		}
	case map[string]any:
		if kind, ok := v["exportType"].(string); ok {
			resource := map[string]string{"user": "system:user", "member": "member:tenant-member", "oper_log": "monitor:oper-log", "login_log": "monitor:login-log"}[kind]
			if resource != "" && p.AnyHidden(resource) {
				delete(v, "query")
			}
		}
		for _, child := range v {
			pruneExportQueries(child, p)
		}
	}
}
func DeletedRoute(resource string) Route {
	result := Route{Resource: resource, Outputs: map[string]string{"items[].deletedAt": resource + ".deletedAt", "items[].deletedBy": resource + ".deletedBy"}}
	for _, field := range resources[resource].Fields {
		if field.Column != "" {
			result.Outputs["items[].values."+field.Column] = resource + "." + field.Code
		}
	}
	return result
}
