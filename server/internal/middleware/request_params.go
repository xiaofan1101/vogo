package middleware

import (
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

const adminAPIPathPrefix = "/api/v1/admin/"

// RejectAmbiguousParams 让后台接口的每个参数只有一种写法、一个来源。FieldPermission 对所有登录后的后台接口
// 已经执行同样的检查；本中间件用于挂在 /api/v1/admin 下其余的分组（如 /auth），使整个后台前缀规则一致。
func RejectAmbiguousParams(r *ghttp.Request) {
	if strings.HasPrefix(r.URL.Path, adminAPIPathPrefix) {
		if err := ambiguousRequestParams(r); err != nil {
			r.SetError(err)
			return
		}
	}
	r.Middleware.Next()
}

// ambiguousRequestParams 拒绝 GoFrame 绑定结果与 GetRequestMap 可能不一致的参数写法。字段守卫和权限中间件
// 按 GetRequestMap 判断请求提交了什么，而 GoFrame 绑定 DTO 时还会把重复的查询参数合并成数组，并按 Go 字段名做
// 大小写折叠、去符号的模糊匹配。因此后台接口要求：
//   - 查询参数的规范键名（fieldpolicy.CanonicalParamKey）不重复，ids=1&ids=2、ids 与 IDS、idſ 同时出现都拒绝；
//   - 数组只能放在 JSON 请求体里；GET 请求没有请求体，只允许 name[]=a&name[]=b 这一种数组写法，
//     ids[0]=1、a[b]=1 这类下标和对象写法一律拒绝；
//   - 表单请求体同样不能用重复键或方括号传数组；
//   - 查询参数和请求体（含表单、上传文件）不能出现同一规范键名，请求体顶层也不能有规范键名相同的两个键。
func ambiguousRequestParams(r *ghttp.Request) error {
	if err := ambiguousQueryKeys(r.Method, r.URL.RawQuery); err != nil {
		return err
	}
	merged := r.GetRequestMap()
	if err := r.GetError(); err != nil {
		return err
	}
	if err := ambiguousFormKeys(r.PostForm); err != nil {
		return err
	}
	// GoFrame 默认忽略未声明字段。新增接口明确拒绝顶层主键，包括空值和别名。
	handler := r.GetServeHandler()
	rejectID := handler != nil && handler.GetMetaTag("rejectId") == "true"
	seen := make(map[string]string, len(merged))
	for key := range merged {
		canonical := fieldpolicy.CanonicalParamKey(key)
		if rejectID && canonical == fieldpolicy.CanonicalParamKey("id") {
			return inputerror.Invalid("common.create_id_forbidden")
		}
		if other, exists := seen[canonical]; exists {
			return inputerror.Invalid("validation.param_duplicate", i18n.Params{"first": other, "second": key})
		}
		seen[canonical] = key
	}
	// 同名键同时出现在查询参数和请求体时，GetRequestMap 只保留请求体的值，按值是否被覆盖识别。
	for key, value := range r.GetQueryMap() {
		if !reflect.DeepEqual(merged[key], value) {
			return inputerror.Invalid("validation.param_in_query_and_body", i18n.Params{"name": key})
		}
	}
	return nil
}

// ambiguousQueryKeys 按 GoFrame 解析查询串的方式逐个检查原始键名：GetQueryMap 只保留重复键的最后一个值，
// 已经看不出重复。
func ambiguousQueryKeys(method, rawQuery string) error {
	allowArray := method == http.MethodGet || method == http.MethodHead
	seen := map[string]string{}
	for _, part := range strings.Split(rawQuery, "&") {
		rawKey, rawValue, _ := strings.Cut(part, "=")
		if rawKey == "" {
			continue
		}
		key, err := url.QueryUnescape(rawKey)
		if err == nil {
			_, err = url.QueryUnescape(rawValue)
		}
		if err != nil {
			return inputerror.Invalid("validation.query_invalid")
		}
		name, isArray := key, false
		if open := bracketStart(key); open >= 0 {
			if !allowArray || key[open:] != "[]" {
				return inputerror.Invalid("validation.query_param_invalid", i18n.Params{"name": key})
			}
			name, isArray = key[:open], true
		}
		canonical := fieldpolicy.CanonicalParamKey(name)
		previous, exists := seen[canonical]
		// 同一个 name[] 可以重复，组成数组；其余任何重复（包括 name[] 与 name、写法不同的别名）都拒绝。
		if exists && !(isArray && previous == key) {
			return inputerror.Invalid("validation.query_param_duplicate", i18n.Params{"name": name})
		}
		seen[canonical] = key
	}
	return nil
}

// ambiguousFormKeys 拒绝表单请求体里的重复键和方括号键：数组只能放在 JSON 请求体里。
func ambiguousFormKeys(form url.Values) error {
	for key, values := range form {
		if len(values) > 1 || bracketStart(key) >= 0 {
			return inputerror.Invalid("validation.form_param_invalid", i18n.Params{"name": key})
		}
	}
	return nil
}

// bracketStart 按 GoFrame 的规则判断键是否为数组或对象写法（含成对方括号），返回左方括号位置，否则返回 -1。
func bracketStart(key string) int {
	open := strings.IndexByte(key, '[')
	if open < 0 || strings.IndexByte(key[open+1:], ']') < 0 {
		return -1
	}
	return open
}
