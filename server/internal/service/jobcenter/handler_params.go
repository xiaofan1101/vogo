package jobcenter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"vogo-agent-scriptspec"

	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	jobmodel "vogo/internal/model/jobcenter"
)

// 任务配置的两部分（见 docs/vogo/design/2026-12-12-agent-builtin-scripts.md）：
//
//   - job_definition.handler_params：不加密的配置，原样复制进执行快照。
//     python、go：{"script": 名称, "params": {不加密的参数}, "secretParams": [加密参数名]}
//     http：{"url", "method", "headers": {不加密的请求头}, "body", "secretHeaders": [加密请求头名]}
//   - job_definition.secret_params：填写人勾选加密的值 {名称: 值}，用平台主密钥信封加密。执行快照不存，
//     分配执行时从当前任务配置取出、解密，放进发给 Agent 的启动命令。
const (
	handlerTypeHTTP      = "http"
	scriptSecretNamesKey = "secretParams"
	httpSecretNamesKey   = "secretHeaders"
	// maxSecretParams 是一个任务最多的加密参数个数，与脚本最多声明的参数个数一致。
	maxSecretParams = scriptspec.MaxParams
)

// errSecretParamsUnavailable 表示执行快照里记的加密参数在当前任务配置里取不到（任务已删除，或加密参数已被删掉、改名）。
var errSecretParamsUnavailable = errors.New("job secret params are unavailable")

// scriptConfig 是 python、go 任务填写的不加密配置。
type scriptConfig struct {
	Script string         `json:"script"`
	Params map[string]any `json:"params"`
}

// httpConfig 是 http 任务填写的不加密配置。
type httpConfig struct {
	URL     string            `json:"url"`
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

var httpMethods = map[string]struct{}{"GET": {}, "POST": {}, "PUT": {}, "PATCH": {}, "DELETE": {}, "HEAD": {}}

func secretNamesKey(handlerType string) string {
	if isScriptHandler(handlerType) {
		return scriptSecretNamesKey
	}
	return httpSecretNamesKey
}

func secretParamNames(inputs []jobmodel.JobSecretParamInput) []string {
	names := make([]string, 0, len(inputs))
	for _, input := range inputs {
		names = append(names, strings.TrimSpace(input.Name))
	}
	return names
}

// validateHandlerParams 校验填写的不加密配置和加密参数名（不依赖 Agent 报的脚本说明的部分）。
func validateHandlerParams(handlerType string, params map[string]any, secretNames []string) error {
	if params == nil {
		params = map[string]any{}
	}
	raw, err := json.Marshal(params)
	if err != nil || len(raw) > maxHandlerParamsBytes {
		return inputError("job.handler_params_too_large")
	}
	if len(secretNames) > maxSecretParams {
		return inputError("job.secret_params_too_many")
	}
	switch strings.TrimSpace(handlerType) {
	case handlerTypeHTTP:
		var config httpConfig
		if err = decodeHandlerParams(raw, &config); err != nil {
			return err
		}
		return validateHTTPConfig(config, secretNames)
	case scriptspec.TypePython, scriptspec.TypeGo:
		var config scriptConfig
		if err = decodeHandlerParams(raw, &config); err != nil {
			return err
		}
		if !scriptspec.ValidName(config.Script) {
			return inputError("job.script_name_invalid")
		}
		if len(config.Params) > scriptspec.MaxParams {
			return inputError("job.handler_params_invalid")
		}
		seen := make(map[string]struct{}, len(secretNames))
		for _, name := range secretNames {
			if !scriptspec.ValidName(name) {
				return inputError("job.secret_param_name_invalid")
			}
			if _, duplicated := seen[name]; duplicated {
				return inputError("job.secret_param_duplicate", i18n.Params{"name": strconv.Quote(name)})
			}
			if _, plain := config.Params[name]; plain {
				return inputError("job.secret_param_also_plain", i18n.Params{"name": strconv.Quote(name)})
			}
			seen[name] = struct{}{}
		}
		return nil
	default:
		return inputError("job.handler_type_unsupported")
	}
}

func validateHTTPConfig(config httpConfig, secretNames []string) error {
	if strings.TrimSpace(config.URL) == "" {
		return inputError("job.http_url_required")
	}
	if len(config.URL) > maxHTTPURLBytes {
		return inputError("job.http_url_too_long", i18n.Params{"max": maxHTTPURLBytes})
	}
	method := strings.ToUpper(strings.TrimSpace(config.Method))
	if method == "" {
		method = "GET"
	}
	if _, ok := httpMethods[method]; !ok {
		return inputError("job.http_method_unsupported")
	}
	if len(config.Headers)+len(secretNames) > maxHTTPHeaders || len([]byte(config.Body)) > maxHTTPBodyBytes {
		return inputError("job.http_payload_too_large")
	}
	seen := make(map[string]struct{}, len(config.Headers)+len(secretNames))
	for key, value := range config.Headers {
		if err := validateHTTPHeader(key, value, seen); err != nil {
			return err
		}
	}
	for _, name := range secretNames {
		if err := validateHTTPHeader(name, "", seen); err != nil {
			return err
		}
	}
	return nil
}

// validateHTTPHeader 校验一个请求头：Agent 自己设置的分片头和连接相关的头不能填，名称不分大小写不能重复。
func validateHTTPHeader(key, value string, seen map[string]struct{}) error {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "host" || lower == "connection" || lower == "proxy-authorization" ||
		lower == "x-vogo-shard-index" || lower == "x-vogo-shard-total" {
		return inputError("job.http_header_forbidden", i18n.Params{"header": strconv.Quote(key)})
	}
	if key == "" || len(key) > maxHTTPHeaderNameBytes || len(value) > maxHTTPHeaderValueBytes || strings.ContainsAny(key+value, "\r\n") {
		return inputError("job.http_header_invalid")
	}
	if _, duplicated := seen[lower]; duplicated {
		return inputError("job.http_header_duplicate", i18n.Params{"header": strconv.Quote(key)})
	}
	seen[lower] = struct{}{}
	return nil
}

// resolveSecretValues 按这次填写的加密参数得出要存的全部值：带了值的用新值，没带值的沿用已保存的值；
// 没有列出的名字不再保存。reusable 为 false（加密参数的去向变了，见 secretDestination）时不能沿用，必须重新填写：
// 否则有编辑权限但不知道密钥的人，把请求地址、脚本参数里的连接地址改成自己的，或让自己的 Agent 领到任务，就能拿到已保存的密钥。
func resolveSecretValues(inputs []jobmodel.JobSecretParamInput, stored map[string]string, reusable bool) (map[string]string, error) {
	result := make(map[string]string, len(inputs))
	for _, input := range inputs {
		name := strings.TrimSpace(input.Name)
		if input.Value == nil && !reusable {
			return nil, inputError("job.secret_param_reenter", i18n.Params{"name": strconv.Quote(name)})
		}
		value, ok := stored[name]
		if input.Value != nil {
			value, ok = *input.Value, *input.Value != ""
		}
		if !ok {
			return nil, inputError("job.secret_param_value_required", i18n.Params{"name": strconv.Quote(name)})
		}
		result[name] = value
	}
	return result, nil
}

// secretDestination 是决定加密参数被发到哪里的全部配置：任务类型、运行环境、Agent 标签选择器（决定哪些 Agent 领到它），
// Python、Go 任务再加脚本名和全部不加密的参数（参数里可能就有连接地址），HTTP 任务再加请求地址的协议和主机（含端口）。
// 其中任何一项变了，已保存的加密参数都不能沿用。
func secretDestination(handlerType string, environmentID int64, selector map[string]string, params map[string]any) string {
	if selector == nil {
		selector = map[string]string{}
	}
	parts := map[string]any{"type": handlerType, "environment": environmentID, "selector": selector}
	if isScriptHandler(handlerType) {
		parts["script"] = params["script"]
		parts["params"] = params["params"]
	} else {
		parts["origin"] = urlOrigin(params["url"])
	}
	encoded, err := json.Marshal(parts)
	if err != nil {
		return "invalid"
	}
	return string(encoded)
}

func urlOrigin(value any) string {
	raw, _ := value.(string)
	target, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "invalid"
	}
	return strings.ToLower(target.Scheme) + "://" + strings.ToLower(target.Host)
}

// validateSecretHTTPValues 校验加密请求头的值。
func validateSecretHTTPValues(values map[string]string) error {
	for _, value := range values {
		if len(value) > maxHTTPHeaderValueBytes || strings.ContainsAny(value, "\r\n") {
			return inputError("job.http_header_invalid")
		}
	}
	return nil
}

// validateScriptParams 按 Agent 报的脚本说明校验不加密的参数和加密参数的值；加密的只能是字符串参数。
func validateScriptParams(spec scriptspec.Spec, plain map[string]any, secrets map[string]string) error {
	params, err := normalizeJSONNumbers(plain)
	if err != nil {
		return inputError("job.handler_params_invalid")
	}
	for name, value := range secrets {
		param, declared := spec.FindParam(name)
		if !declared {
			return inputError("job.script_param_undeclared", i18n.Params{"name": strconv.Quote(name)})
		}
		if param.Type != scriptspec.ParamString {
			return inputError("job.secret_param_not_string", i18n.Params{"name": strconv.Quote(name)})
		}
		params[name] = value
	}
	if _, err = scriptspec.ValidateParams(spec, params); err != nil {
		var paramErr *scriptspec.ParamError
		if key, ok := scriptParamReasonKeys[paramReason(err, &paramErr)]; ok {
			return inputError(key, i18n.Params{"name": strconv.Quote(paramErr.Param)})
		}
		return inputError("job.handler_params_invalid")
	}
	return nil
}

// scriptParamReasonKeys 是参数校验不通过的原因对应的提示编码。
var scriptParamReasonKeys = map[string]string{
	scriptspec.ReasonUndeclared: "job.script_param_undeclared",
	scriptspec.ReasonRequired:   "job.script_param_required",
	scriptspec.ReasonType:       "job.script_param_type",
	scriptspec.ReasonLength:     "job.script_param_length",
	scriptspec.ReasonEnum:       "job.script_param_enum",
	scriptspec.ReasonPattern:    "job.script_param_pattern",
	scriptspec.ReasonRange:      "job.script_param_range",
}

func paramReason(err error, target **scriptspec.ParamError) string {
	if errors.As(err, target) {
		return (*target).Reason
	}
	return ""
}

// normalizeJSONNumbers 把参数重新编解码一次，数字统一成 json.Number，与 Agent 解码启动命令的方式一致。
func normalizeJSONNumbers(values map[string]any) (map[string]any, error) {
	raw, err := json.Marshal(values)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	result := map[string]any{}
	if err = decoder.Decode(&result); err != nil {
		return nil, err
	}
	return result, nil
}

// storedHandlerParams 是要存的不加密配置：填写的配置加上加密参数名（按名称排序）。
func storedHandlerParams(handlerType string, plain map[string]any, secretNames []string) map[string]any {
	result := make(map[string]any, len(plain)+1)
	for key, value := range plain {
		result[key] = value
	}
	if len(secretNames) > 0 {
		names := append([]string(nil), secretNames...)
		sort.Strings(names)
		result[secretNamesKey(handlerType)] = names
	}
	return result
}

// splitStoredHandlerParams 把存的不加密配置拆回填写的配置和加密参数名。
func splitStoredHandlerParams(handlerType string, stored map[string]any) (map[string]any, []string) {
	plain := make(map[string]any, len(stored))
	for key, value := range stored {
		plain[key] = value
	}
	key := secretNamesKey(handlerType)
	names := stringList(plain[key])
	delete(plain, key)
	return plain, names
}

func stringList(value any) []string {
	items, _ := value.([]any)
	result := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok {
			result = append(result, text)
		}
	}
	if typed, ok := value.([]string); ok {
		result = append(result, typed...)
	}
	return result
}

// assignmentPayload 是发给 Agent 的启动命令：执行快照里的不加密配置，加上从当前任务配置取出、解密的加密参数值。
// 快照记的加密参数取不到时返回 errSecretParamsUnavailable，这次执行失败。
func assignmentPayload(handlerType string, snapshot map[string]any, secrets map[string]string) (json.RawMessage, error) {
	plain, names := splitStoredHandlerParams(handlerType, snapshot)
	values := make(map[string]string, len(names))
	for _, name := range names {
		value, ok := secrets[name]
		if !ok {
			return nil, errSecretParamsUnavailable
		}
		values[name] = value
	}
	var payload any
	if isScriptHandler(handlerType) {
		params, _ := plain["params"].(map[string]any)
		merged := make(map[string]any, len(params)+len(values))
		for key, value := range params {
			merged[key] = value
		}
		for key, value := range values {
			merged[key] = value
		}
		payload = map[string]any{"script": plain["script"], "params": merged, scriptSecretNamesKey: names}
	} else {
		headers := map[string]any{}
		if current, ok := plain["headers"].(map[string]any); ok {
			for key, value := range current {
				headers[key] = value
			}
		}
		for key, value := range values {
			headers[key] = value
		}
		request := make(map[string]any, len(plain)+1)
		for key, value := range plain {
			request[key] = value
		}
		request["headers"] = headers
		request[httpSecretNamesKey] = names
		payload = request
	}
	encoded, err := json.Marshal(payload)
	return json.RawMessage(encoded), err
}

// encryptJobSecrets 加密要存的加密参数值；没有加密参数时存空对象，不需要加密主密钥。
func encryptJobSecrets(ctx context.Context, tenantID string, jobID int64, values map[string]string) (map[string]any, error) {
	if len(values) == 0 {
		return map[string]any{}, nil
	}
	plain := make(map[string]any, len(values))
	for key, value := range values {
		plain[key] = value
	}
	return envelope.EncryptJSONObject(ctx, tenantID, jobID, PurposeJobSecretParams, plain)
}

// decryptJobSecrets 解开任务存的加密参数值。
func decryptJobSecrets(ctx context.Context, tenantID string, jobID int64, stored *gjson.Json) (map[string]string, error) {
	result := map[string]string{}
	if stored == nil || len(stored.Map()) == 0 {
		return result, nil
	}
	plain, err := envelope.DecryptJSONObject(ctx, tenantID, jobID, PurposeJobSecretParams, stored.Map())
	if err != nil {
		return nil, err
	}
	for key, value := range plain {
		text, ok := value.(string)
		if !ok {
			return nil, envelope.ErrMalformed
		}
		result[key] = text
	}
	return result, nil
}

// validateJobConfiguration 校验要依赖当前数据的部分：HTTP 任务的加密请求头值；python、go 任务的脚本必须是运行环境里
// Agent 报过的内置脚本，参数和加密参数的值按它的脚本说明校验。
func validateJobConfiguration(ctx context.Context, tenantID string, input jobmodel.JobCreateInput, secrets map[string]string) error {
	if !isScriptHandler(input.HandlerType) {
		return validateSecretHTTPValues(secrets)
	}
	raw, err := json.Marshal(input.HandlerParams)
	if err != nil {
		return inputError("job.handler_params_invalid")
	}
	var config scriptConfig
	if err = decodeHandlerParams(raw, &config); err != nil {
		return err
	}
	spec, found, err := environmentScript(ctx, nil, tenantID, input.EnvironmentId, input.HandlerType, config.Script)
	if err != nil {
		return err
	}
	if !found {
		return inputError("job.script_not_available", i18n.Params{"script": strconv.Quote(config.Script)})
	}
	return validateScriptParams(spec, config.Params, secrets)
}
