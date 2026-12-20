package apisweep

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

// 请求的几种填法（同一个接口可以按几种填法各调一次）：
//   - variantRequired：只填必填项，列表接口就是不带筛选的第一页；
//   - variantFull：可填的都填上，列表接口带上全部筛选条件，覆盖拼条件的分支；
//   - variantUpdate：编辑接口用列表里的一行当请求体，改回原值；
//   - variantCreate：新增接口去掉 id 新建一条，名称、编码这类要唯一的字段换成新值；
//   - variantRoundTrip：保存接口用同路径读接口返回的对象当请求体，配置原样存回去。
const (
	variantRequired  = "required"
	variantFull      = "full"
	variantUpdate    = "update"
	variantCreate    = "create"
	variantRoundTrip = "roundtrip"
)

// sweepPassword 是巡检里改密码、建账号用的密码，满足后台的密码强度规则；只在一次性测试库里用。
const sweepPassword = "Sweep#2026-apisweep"

var uniqueSeq atomic.Int64

// request 是一次调用的参数：查询参数、JSON 请求体或上传文件；as 不为空时只用这个身份调用。
type request struct {
	query     map[string]any
	body      map[string]any
	files     map[string]string // 字段名 → 文件种类（见 fileContent）
	header    map[string]string // 额外的请求头，例如企业登录回调要带上发起登录时下发的 Cookie
	as        *identity
	wantError *failureExpectation // 只有显式反例填写，不能替代正向调用
	after     func()              // 本次请求完成后清理用例临时状态
}

type builder struct {
	op      *operation
	h       *harvest
	variant string
}

// build 按填法生成请求；返回 false 表示这种填法不适用（例如没有可编辑的行）。
func build(op *operation, h *harvest, variant string) (request, bool) {
	b := builder{op: op, h: h, variant: variant}
	req := request{query: map[string]any{}, files: map[string]string{}}
	for name, s := range op.queryParams {
		if v, ok := b.field(name, s, op.required[name]); ok {
			req.query[name] = v
		}
	}
	if variant == variantFull && op.queryParams["sortBy"] != nil {
		if fields := listSortFields(op); len(fields) > 0 {
			req.query["sortBy"], req.query["sortDirection"] = fields[0], "asc"
		}
	}
	for name, s := range op.pathParams {
		if v, ok := b.field(name, s, true); ok {
			req.query[name] = v
		}
	}
	if op.bodySchema == nil {
		// 没有请求体的接口按一种填法调一次：新建接口（如数据导出的新建）只有 create 这一种填法。
		return req, variant == variantRequired || variant == variantFull || variant == variantCreate
	}
	seed, ok := b.seed()
	if !ok {
		return req, false
	}
	req.body = b.object(op.bodySchema, seed, true)
	for name, s := range op.bodySchema.Properties {
		if s != nil && (s.Format == "binary" || s.Items != nil && s.Items.Format == "binary") {
			delete(req.body, name)
			req.files[name] = fileKindFor(op.Path, name)
		}
	}
	return req, true
}

// seed 是请求体的起点：编辑用列表里的行，保存配置用读接口的对象，其余从空对象开始。
func (b builder) seed() (map[string]any, bool) {
	switch b.variant {
	case variantUpdate, variantCreate:
		row := b.h.rowFor(b.op.modulePrefix())
		if row == nil {
			row = map[string]any{}
		}
		if b.variant == variantCreate {
			delete(row, "id")
			for name, v := range row {
				if s, ok := v.(string); ok && needsUnique(name) {
					row[name] = uniqueString(name, s)
				}
			}
		}
		return row, true
	case variantRoundTrip:
		obj := b.h.objectFor(b.op.Path)
		return obj, obj != nil
	}
	return map[string]any{}, true
}

// object 按 schema 填一个对象：seed 里有且 schema 里有的字段照用，其余按填法生成。
func (b builder) object(s *schema, seed map[string]any, top bool) map[string]any {
	out := map[string]any{}
	required := map[string]bool{}
	for _, name := range s.Required {
		required[name] = true
	}
	for name, prop := range s.Properties {
		prop = b.op.resolve(prop)
		if prop == nil {
			continue
		}
		if v, ok := seed[name]; ok && v != nil {
			out[name] = v
			continue
		}
		if b.variant == variantCreate && top && name == "id" {
			continue
		}
		if v, ok := b.field(name, prop, required[name]); ok {
			out[name] = v
		}
	}
	return out
}

// field 给一个字段取值；返回 false 表示不填。
func (b builder) field(name string, s *schema, required bool) (any, bool) {
	s = b.op.resolve(s)
	if s == nil {
		return nil, false
	}
	if !required && b.variant == variantRequired && name != "page" && name != "pageSize" {
		return nil, false
	}
	if name == "page" {
		return 1, true
	}
	if name == "pageSize" {
		return 10, true
	}
	if name == "filters" {
		return filtersFor(b.op.Path), true
	}
	if isVerificationCode(b.op.Path, name) {
		return verificationCode, true
	}
	if isIDField(name) || name == "ids" || strings.HasSuffix(name, "Ids") {
		if v, ok := b.h.idFor(b.op.modulePrefix(), name, b.op.Method != http.MethodGet); ok {
			if s.Type == "array" {
				return []any{v}, true
			}
			return v, true
		}
		if !required {
			return nil, false
		}
	}
	return b.generate(name, s)
}

func (b builder) generate(name string, s *schema) (any, bool) {
	if len(s.Enum) > 0 {
		return s.Enum[0], true
	}
	if s.Default != nil {
		return s.Default, true
	}
	switch s.Type {
	case "integer", "number":
		return integerFor(name, s), true
	case "boolean":
		return false, true
	case "array":
		item, ok := b.generate(strings.TrimSuffix(name, "s"), b.op.resolve(s.Items))
		if !ok {
			return []any{}, true
		}
		return []any{item}, true
	case "object":
		if len(s.Properties) == 0 {
			return map[string]any{}, true
		}
		return b.object(s, map[string]any{}, false), true
	}
	return stringFor(name, s), true
}

func integerFor(name string, s *schema) any {
	if s.Minimum != nil {
		if n, err := s.Minimum.Int64(); err == nil && n > 0 {
			return n
		}
	}
	lower := strings.ToLower(name)
	if strings.Contains(lower, "sort") || strings.Contains(lower, "offset") {
		return 0
	}
	return 1
}

// stringCandidates 按顺序试，取第一个符合格式、长度要求的；字段名能看出用途时先用对应的值。
var stringCandidates = []string{"apisweep", "13900000000", "1", "a", "2026-12-15", "127.0.0.1", "https://example.com"}

func stringFor(name string, s *schema) string {
	value := namedString(name, s)
	if s.Pattern == "" {
		return fit(value, s)
	}
	re, err := regexp.Compile(s.Pattern)
	if err != nil {
		return fit(value, s)
	}
	for _, candidate := range append([]string{value}, stringCandidates...) {
		if candidate = fit(candidate, s); re.MatchString(candidate) {
			return candidate
		}
	}
	return fit(value, s)
}

func namedString(name string, s *schema) string {
	lower := strings.ToLower(name)
	switch {
	case s.Format == "email" || strings.Contains(lower, "email"):
		return fmt.Sprintf("apisweep%d@example.com", uniqueSeq.Add(1))
	case s.Format == "date-time":
		return time.Now().UTC().Format(time.RFC3339)
	case s.Format == "date":
		return time.Now().Format(time.DateOnly)
	case s.Format == "uri" || strings.Contains(lower, "url"):
		return "https://example.com/apisweep"
	case strings.Contains(lower, "password"):
		return sweepPassword
	case strings.Contains(lower, "phone") || strings.Contains(lower, "mobile"):
		return "13900000000"
	case strings.Contains(lower, "keyword") || lower == "name" || lower == "title":
		return "租户测试"
	case isTimeName(name):
		return timeFor(name)
	case strings.Contains(lower, "date"):
		return time.Now().Format(time.DateOnly)
	case strings.Contains(lower, "ip"):
		return "127.0.0.1"
	case strings.Contains(lower, "color"):
		return "#1677ff"
	}
	return "apisweep"
}

// verificationCode 是巡检填的验证码、动态码：格式对（6 位数字），内容不对，接口会走到校验验证码这一步。
const verificationCode = "123456"

// isVerificationCode 判断 code 字段是验证码还是编码：二次验证、短信、邮箱、找回密码这些接口里的 code 是验证码。
func isVerificationCode(path, name string) bool {
	if name != "code" && name != "otp" && name != "totp" {
		return false
	}
	for _, part := range []string{"mfa", "verify", "/sms/", "/email/", "forgot", "/phone/", "password", "reauth"} {
		if strings.Contains(path, part) {
			return true
		}
	}
	return false
}

// isTimeName 按字段名认出时间：createdAt、startedFrom、validUntil、since 这类。
func isTimeName(name string) bool {
	lower := strings.ToLower(name)
	if lower == "since" || lower == "until" || lower == "from" || lower == "to" || lower == "at" {
		return true
	}
	for _, suffix := range []string{"At", "From", "To", "Until", "Since", "Time"} {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return strings.Contains(lower, "time") && !strings.Contains(lower, "zone") && !strings.Contains(lower, "timeout")
}

// timeFor 让时间范围覆盖最近一个月：起点取 30 天前，终点取明天，其余取现在；带时区偏移（列表的时间筛选只认这种写法）。
func timeFor(name string) string {
	now := time.Now()
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, "from") || strings.HasSuffix(lower, "since"):
		now = now.AddDate(0, 0, -30)
	case strings.HasSuffix(lower, "to") || strings.HasSuffix(lower, "until"):
		now = now.AddDate(0, 0, 1)
	case strings.HasPrefix(lower, "start"):
		now = now.AddDate(0, 0, -30)
	case strings.HasPrefix(lower, "end"):
		now = now.AddDate(0, 0, 1)
	}
	return now.Format(time.RFC3339)
}

// fit 让字符串满足长度限制。
func fit(v string, s *schema) string {
	if s.MaxLength != nil && len([]rune(v)) > *s.MaxLength {
		v = string([]rune(v)[:*s.MaxLength])
	}
	for s.MinLength != nil && len([]rune(v)) < *s.MinLength {
		v += "0"
	}
	return v
}

func needsUnique(name string) bool {
	lower := strings.ToLower(name)
	for _, part := range []string{"name", "code", "key", "title", "phone", "email", "username", "domain", "slug", "path"} {
		if strings.Contains(lower, part) {
			return true
		}
	}
	return false
}

// uniqueString 在原值后面拼一个序号，保持原来的格式（邮箱拼在 @ 前，手机号换后几位）。
func uniqueString(name, original string) string {
	n := uniqueSeq.Add(1)
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "email"):
		if at := strings.Index(original, "@"); at > 0 {
			return fmt.Sprintf("%s%d%s", original[:at], n, original[at:])
		}
	case strings.Contains(lower, "phone"):
		return fmt.Sprintf("139%08d", n)
	}
	return fmt.Sprintf("%s_s%d", original, n)
}
