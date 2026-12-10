package contract

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Endpoint struct {
	Method      string
	Path        string
	Request     string
	Response    string
	Summary     string
	Tag         string
	OperationId string
	Permission  string

	requestSchema  string
	responseSchema string
	requestFields  []schemaField
	requestMime    string
}

type Spec struct {
	Endpoints []Endpoint
	Schemas   map[string]interface{}
}

type apiMeta struct {
	Ref     typeRef
	Path    string
	Method  string
	Tag     string
	Summary string
	Mime    string
}

type controllerMethod struct {
	Request  typeRef
	Response typeRef
}

type typeRef struct {
	PackagePath string
	Name        string
}

func (r typeRef) key() string {
	return r.PackagePath + "." + r.Name
}

type schemaField struct {
	Name     string
	In       string
	Required bool
	Schema   map[string]interface{}
}

type routeBinding struct {
	Prefix     string
	Controller string
	Method     string
}

var (
	groupPattern                = regexp.MustCompile(`(?:s|group)\.Group\("([^"]+)"`)
	bindPattern                 = regexp.MustCompile(`group\.Bind\((?:\w+\.)?(\w+)\.(\w+)\)`)
	permissionPattern           = regexp.MustCompile(`^"([A-Z]+) ([^"]+)":\s+\{(.+)\},?$`)
	codesPattern                = regexp.MustCompile(`codes:\s+\[\]string\{([^}]*)\}`)
	createPattern               = regexp.MustCompile(`createCode:\s+"([^"]+)"`)
	updatePattern               = regexp.MustCompile(`updateCode:\s+"([^"]+)"`)
	exemptKeyPattern            = regexp.MustCompile(`"([A-Z]+ /admin/[^"]+)"`)
	pathParamPattern            = regexp.MustCompile(`\{([^{}]+)\}`)
	operationIDSeparatorPattern = regexp.MustCompile(`[^A-Za-z0-9]+`)
)

func Generate(serverRoot string) (Spec, error) {
	registry, err := parseAPIRegistry(serverRoot)
	if err != nil {
		return Spec{}, err
	}
	controllerMethods := make(map[string]controllerMethod)
	for _, dir := range []string{
		filepath.Join(serverRoot, "internal", "controller", "admin"),
		filepath.Join(serverRoot, "internal", "controller", "api"),
	} {
		items, err := parseControllerMethods(dir)
		if err != nil {
			return Spec{}, err
		}
		for name, method := range items {
			controllerMethods[name] = method
		}
	}
	bindings, generatedPrefix, err := scanRouteSource(filepath.Join(serverRoot, "internal", "router"))
	if err != nil {
		return Spec{}, err
	}
	permissionFile := filepath.Join(serverRoot, "internal", "middleware", "permission.go")
	modules, err := readGeneratedModules(filepath.Join(serverRoot, "internal", "controller", "admin"))
	if err != nil {
		return Spec{}, err
	}
	permissions, err := permissionRules(permissionFile, modules)
	if err != nil {
		return Spec{}, err
	}
	generatedBindings, err := generatedRouteBindings(modules, generatedPrefix)
	if err != nil {
		return Spec{}, err
	}
	bindings = append(bindings, generatedBindings...)
	exemptRoutes, err := parsePermissionExemptRoutes(permissionFile)
	if err != nil {
		return Spec{}, err
	}

	endpoints := make([]Endpoint, 0, len(bindings))
	for _, binding := range bindings {
		controllerMethod, ok := controllerMethods[binding.Controller+"."+binding.Method]
		if !ok {
			return Spec{}, fmt.Errorf("bound controller method %s.%s was not discovered", binding.Controller, binding.Method)
		}
		meta, ok := registry.metas[controllerMethod.Request.key()]
		if !ok {
			return Spec{}, fmt.Errorf("bound request type %s has no GoFrame route metadata", controllerMethod.Request.key())
		}
		fullPath := joinRoute(binding.Prefix, meta.Path)
		method := strings.ToUpper(meta.Method)
		endpoints = append(endpoints, Endpoint{
			Method:         method,
			Path:           fullPath,
			Request:        controllerMethod.Request.Name,
			Response:       controllerMethod.Response.Name,
			Summary:        meta.Summary,
			Tag:            meta.Tag,
			OperationId:    strings.TrimSuffix(controllerMethod.Request.Name, "Req"),
			Permission:     permissionFor(permissions, exemptRoutes, method, fullPath),
			requestSchema:  registry.componentName(controllerMethod.Request),
			responseSchema: registry.componentName(controllerMethod.Response),
			requestFields:  registry.fields(controllerMethod.Request),
			requestMime:    meta.Mime,
		})
	}

	if unmatched := unmatchedPermissionRules(permissions, endpoints); len(unmatched) > 0 {
		return Spec{}, fmt.Errorf("permission rules without a route, remove them from internal/middleware/permission.go: %s", strings.Join(unmatched, "; "))
	}
	sort.Slice(endpoints, func(i, j int) bool {
		if endpoints[i].Path == endpoints[j].Path {
			return endpoints[i].Method < endpoints[j].Method
		}
		return endpoints[i].Path < endpoints[j].Path
	})
	assignUniqueOperationIDs(endpoints)
	return Spec{Endpoints: endpoints, Schemas: registry.schemas()}, nil
}

// unmatchedPermissionRules 返回没有对应接口的权限规则，按字母序排列；接口删了而规则没删时会出现在这里。
func unmatchedPermissionRules(rules map[string]string, endpoints []Endpoint) []string {
	routes := make(map[string]struct{}, len(endpoints))
	for _, endpoint := range endpoints {
		routes[endpoint.Method+" "+stripApiPrefix(normalizeRoutePath(endpoint.Path))] = struct{}{}
	}
	var unmatched []string
	for key := range rules {
		if _, ok := routes[key]; !ok {
			unmatched = append(unmatched, key)
		}
	}
	sort.Strings(unmatched)
	return unmatched
}

func assignUniqueOperationIDs(endpoints []Endpoint) {
	counts := make(map[string]int, len(endpoints))
	for _, endpoint := range endpoints {
		counts[endpoint.OperationId]++
	}
	for i := range endpoints {
		if counts[endpoints[i].OperationId] < 2 {
			continue
		}
		suffix := operationIDSeparatorPattern.ReplaceAllString(endpoints[i].Method+"_"+endpoints[i].Path, "_")
		endpoints[i].OperationId += "_" + strings.Trim(suffix, "_")
	}
}

func RenderMarkdown(spec Spec) []byte {
	var out strings.Builder
	out.WriteString("# Vogo API Contract\n\n")
	out.WriteString("> Generated by `cd apps/server && go run ./hack/tools/gen-api-contract` from GoFrame API metadata and route bindings.\n\n")

	rows := [][]string{{"Method", "Path", "Request", "Response", "Permission", "Summary"}}
	for _, endpoint := range spec.Endpoints {
		rows = append(rows, []string{
			fmt.Sprintf("`%s`", endpoint.Method),
			fmt.Sprintf("`%s`", endpoint.Path),
			fmt.Sprintf("`%s`", endpoint.Request),
			fmt.Sprintf("`%s`", endpoint.Response),
			fmt.Sprintf("`%s`", endpoint.Permission),
			escapeMarkdownCell(endpoint.Summary),
		})
	}
	widths := markdownColumnWidths(rows)
	writeMarkdownRow(&out, rows[0], widths)
	writeMarkdownSeparator(&out, widths)
	for _, row := range rows[1:] {
		writeMarkdownRow(&out, row, widths)
	}
	return []byte(out.String())
}

func markdownColumnWidths(rows [][]string) []int {
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, cell := range row {
			if width := markdownDisplayWidth(cell); width > widths[i] {
				widths[i] = width
			}
		}
	}
	return widths
}

func writeMarkdownRow(out *strings.Builder, row []string, widths []int) {
	out.WriteString("|")
	for i, cell := range row {
		out.WriteString(" ")
		out.WriteString(cell)
		out.WriteString(strings.Repeat(" ", widths[i]-markdownDisplayWidth(cell)))
		out.WriteString(" |")
	}
	out.WriteString("\n")
}

func writeMarkdownSeparator(out *strings.Builder, widths []int) {
	out.WriteString("|")
	for _, width := range widths {
		out.WriteString(" ")
		out.WriteString(strings.Repeat("-", width))
		out.WriteString(" |")
	}
	out.WriteString("\n")
}

func markdownDisplayWidth(value string) int {
	width := 0
	for _, r := range value {
		if isWideMarkdownRune(r) {
			width += 2
		} else {
			width++
		}
	}
	return width
}

func isWideMarkdownRune(r rune) bool {
	return (r >= 0x1100 && r <= 0x115F) ||
		(r >= 0x2E80 && r <= 0xA4CF) ||
		(r >= 0xAC00 && r <= 0xD7A3) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0xFE10 && r <= 0xFE19) ||
		(r >= 0xFE30 && r <= 0xFE6F) ||
		(r >= 0xFF00 && r <= 0xFF60) ||
		(r >= 0xFFE0 && r <= 0xFFE6)
}

func RenderOpenAPI(spec Spec) ([]byte, error) {
	components := openAPIComponents()
	componentSchemas := components["schemas"].(map[string]interface{})
	for name, schema := range spec.Schemas {
		componentSchemas[name] = schema
	}
	doc := map[string]interface{}{
		"openapi": "3.0.3",
		"info": map[string]string{
			"title":   "Vogo Admin API",
			"version": "1.0.0",
		},
		"components": components,
		"paths":      map[string]map[string]interface{}{},
	}
	paths := doc["paths"].(map[string]map[string]interface{})
	for _, endpoint := range spec.Endpoints {
		if paths[endpoint.Path] == nil {
			paths[endpoint.Path] = map[string]interface{}{}
		}
		operation := map[string]interface{}{
			"operationId":     endpoint.OperationId,
			"summary":         endpoint.Summary,
			"tags":            []string{endpoint.Tag},
			"x-permission":    endpoint.Permission,
			"x-request-type":  endpoint.Request,
			"x-response-type": endpoint.Response,
			"responses":       openAPIResponses(endpoint),
		}
		if endpointRequiresBearerAuth(endpoint) {
			operation["security"] = []map[string][]string{{"bearerAuth": {}}}
		}
		if isOptionalBearerEndpoint(endpoint) {
			operation["security"] = []map[string][]string{{}, {"bearerAuth": {}}}
			operation["description"] = "Authorization Bearer Token 可选；未携带或会话已失效时仍按幂等退出处理。"
		}
		if parameters := openAPIParameters(endpoint); len(parameters) > 0 {
			operation["parameters"] = parameters
		}
		if methodHasJSONBody(endpoint.Method) && endpoint.requestSchema != "" && requestHasBodyFields(endpoint) {
			contentType := endpoint.requestMime
			if contentType == "" {
				if requestHasBinaryField(endpoint) {
					contentType = "multipart/form-data"
				} else {
					contentType = "application/json"
				}
			}
			requestBody := map[string]interface{}{
				"content": map[string]interface{}{
					contentType: map[string]interface{}{
						"schema": map[string]interface{}{"$ref": "#/components/schemas/" + endpoint.requestSchema},
					},
				},
			}
			if requestBodyRequired(endpoint) {
				requestBody["required"] = true
			}
			operation["requestBody"] = requestBody
		}
		applyDirectRequestContract(operation, endpoint)
		paths[endpoint.Path][strings.ToLower(endpoint.Method)] = operation
	}
	return json.MarshalIndent(doc, "", "  ")
}

func openAPIComponents() map[string]interface{} {
	responseProperties := map[string]interface{}{
		"code":      map[string]string{"type": "integer"},
		"message":   map[string]string{"type": "string"},
		"timestamp": map[string]string{"type": "integer", "format": "int64"},
		"traceId":   map[string]string{"type": "string"},
	}
	successProperties := cloneOpenAPIProperties(responseProperties)
	successProperties["data"] = map[string]interface{}{"nullable": true}
	errorProperties := cloneOpenAPIProperties(responseProperties)
	errorProperties["data"] = map[string]interface{}{"nullable": true}
	return map[string]interface{}{
		"securitySchemes": map[string]interface{}{
			"bearerAuth": map[string]string{
				"type":         "http",
				"scheme":       "bearer",
				"bearerFormat": "JWT",
			},
		},
		"schemas": map[string]interface{}{
			"SuccessResponse": map[string]interface{}{
				"type":       "object",
				"required":   []string{"code", "message", "timestamp", "traceId"},
				"properties": successProperties,
			},
			"ErrorResponse": map[string]interface{}{
				"type":       "object",
				"required":   []string{"code", "message", "timestamp", "traceId"},
				"properties": errorProperties,
			},
		},
	}
}

func cloneOpenAPIProperties(source map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{}, len(source)+1)
	for key, value := range source {
		result[key] = value
	}
	return result
}

func openAPIResponses(endpoint Endpoint) map[string]interface{} {
	if mode, ok := directResponseModes[endpoint.Method+" "+endpoint.Path]; ok {
		return directResponses(endpoint, mode)
	}
	responses := map[string]interface{}{
		"200": openAPISuccessResponse(endpoint.responseSchema),
		"400": openAPIJSONResponse("请求参数或业务校验失败", "ErrorResponse"),
		"500": openAPIJSONResponse("服务器内部错误", "ErrorResponse"),
	}
	if endpointRequiresBearerAuth(endpoint) {
		responses["401"] = openAPIJSONResponse("身份认证失败", "ErrorResponse")
		responses["403"] = openAPIJSONResponse("权限不足", "ErrorResponse")
	}
	return responses
}

func openAPISuccessResponse(responseSchema string) map[string]interface{} {
	schema := map[string]interface{}{"$ref": "#/components/schemas/SuccessResponse"}
	if responseSchema != "" {
		schema = map[string]interface{}{
			"allOf": []interface{}{
				map[string]interface{}{"$ref": "#/components/schemas/SuccessResponse"},
				map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"data": map[string]interface{}{"$ref": "#/components/schemas/" + responseSchema},
					},
				},
			},
		}
	}
	return map[string]interface{}{
		"description": "请求成功",
		"content": map[string]interface{}{
			"application/json": map[string]interface{}{"schema": schema},
		},
	}
}

func endpointRequiresBearerAuth(endpoint Endpoint) bool {
	if isOptionalBearerEndpoint(endpoint) {
		return false
	}
	if endpoint.Permission != "public" {
		return true
	}
	if endpoint.Path == "/api/v1/job/trigger" || endpoint.Path == "/api/v1/member/profile" || endpoint.Path == "/api/v1/notifications/v2" {
		return true
	}
	if strings.HasPrefix(endpoint.Path, "/api/v1/member/") {
		switch strings.TrimPrefix(endpoint.Path, "/api/v1/member/") {
		case "security", "security/reauth/password", "identities/bind/confirm", "identities/unbind", "phone/bind", "phone/change", "phone/unbind", "password/set", "logout":
			return true
		}
	}
	return strings.HasPrefix(endpoint.Path, "/api/v1/configs/") || strings.HasPrefix(endpoint.Path, "/api/v1/configfiles/")
}

func isOptionalBearerEndpoint(endpoint Endpoint) bool {
	return endpoint.Method == "POST" && endpoint.Path == "/api/v1/admin/auth/logout"
}

func openAPIJSONResponse(description, schema string) map[string]interface{} {
	return map[string]interface{}{
		"description": description,
		"content": map[string]interface{}{
			"application/json": map[string]interface{}{
				"schema": map[string]string{"$ref": "#/components/schemas/" + schema},
			},
		},
	}
}

func openAPIParameters(endpoint Endpoint) []map[string]interface{} {
	parameters := make([]map[string]interface{}, 0, len(endpoint.requestFields))
	seen := make(map[string]struct{})
	for _, field := range endpoint.requestFields {
		location := field.In
		if location == "" && !methodHasJSONBody(endpoint.Method) {
			location = "query"
		}
		if location != "path" && location != "query" {
			continue
		}
		required := field.Required
		if location == "path" {
			required = true
		}
		parameters = append(parameters, map[string]interface{}{
			"name":     field.Name,
			"in":       location,
			"required": required,
			"schema":   cloneSchema(field.Schema),
		})
		seen[location+":"+field.Name] = struct{}{}
	}
	for _, match := range pathParamPattern.FindAllStringSubmatch(endpoint.Path, -1) {
		if _, ok := seen["path:"+match[1]]; ok {
			continue
		}
		parameters = append(parameters, map[string]interface{}{
			"name":     match[1],
			"in":       "path",
			"required": true,
			"schema":   map[string]interface{}{"type": "string"},
		})
	}
	return parameters
}

func requestHasBodyFields(endpoint Endpoint) bool {
	for _, field := range endpoint.requestFields {
		if field.In != "path" && field.In != "query" {
			return true
		}
	}
	return false
}

func requestHasBinaryField(endpoint Endpoint) bool {
	for _, field := range endpoint.requestFields {
		if field.Schema["format"] == "binary" {
			return true
		}
	}
	return false
}

func requestBodyRequired(endpoint Endpoint) bool {
	for _, field := range endpoint.requestFields {
		if field.Required && field.In != "path" && field.In != "query" {
			return true
		}
	}
	return false
}

func methodHasJSONBody(method string) bool {
	switch strings.ToUpper(method) {
	case "POST", "PUT", "PATCH":
		return true
	default:
		return false
	}
}

type directResponseMode string

const (
	directBinary        directResponseMode = "binary"
	directAttachment    directResponseMode = "attachment"
	directDownload      directResponseMode = "download"
	directSSE           directResponseMode = "sse"
	directJSON          directResponseMode = "json"
	directRawConfig     directResponseMode = "raw-config"
	directPlainCallback directResponseMode = "plain-callback"
	directJSONCallback  directResponseMode = "json-callback"
	directMemberPage    directResponseMode = "member-page"
	directMemberEvent   directResponseMode = "member-event"
	directHealth        directResponseMode = "health"
)

var directResponseModes = map[string]directResponseMode{
	"GET /api/v1/member/oauth/entry":                                 directMemberPage,
	"GET /api/v1/member/oauth/callback/{provider}/{appRef}":          directMemberPage,
	"POST /api/v1/member/oauth/callback/apple/{appRef}":              directMemberPage,
	"GET /api/v1/member/oauth/resume":                                directMemberPage,
	"GET /api/v1/member/qr/scan":                                     directMemberPage,
	"GET /api/v1/member/qr/confirm":                                  directMemberPage,
	"POST /api/v1/member/oauth/events/apple/{appRef}/{scope}":        directMemberEvent,
	"POST /api/v1/member/oauth/events/alipay/{appRef}/{scope}":       directMemberEvent,
	"POST /api/v1/admin/agent-manager/configurations/package":        directBinary,
	"GET /api/v1/attachment/download":                                directAttachment,
	"GET /api/v1/admin/platform/backup/download":                     directDownload,
	"GET /api/v1/admin/job-center/executions/logs/stream":            directSSE,
	"GET /api/v1/admin/notice/inbox/stream":                          directSSE,
	"GET /api/v1/configs/{appId}/{cluster}/{namespace}":              directJSON,
	"GET /api/v1/configfiles/{format}/{appId}/{cluster}/{namespace}": directRawConfig,
	"GET /api/v1/notifications/v2":                                   directJSON,
	"POST /api/v1/payment/alipay/callback":                           directPlainCallback,
	"POST /api/v1/payment/wechat-pay/callback":                       directJSONCallback,
	"GET /api/v1/health":                                             directHealth,
	"GET /api/v1/health/live":                                        directHealth,
}

func applyDirectRequestContract(operation map[string]interface{}, endpoint Endpoint) {
	switch endpoint.Method + " " + endpoint.Path {
	case "POST /api/v1/payment/alipay/callback", "POST /api/v1/member/oauth/events/alipay/{appRef}/{scope}":
		operation["requestBody"] = map[string]interface{}{
			"required": true,
			"content": map[string]interface{}{
				"application/x-www-form-urlencoded": map[string]interface{}{
					"schema": map[string]interface{}{
						"type":                 "object",
						"additionalProperties": map[string]interface{}{"type": "string"},
					},
				},
			},
		}
	case "POST /api/v1/payment/wechat-pay/callback":
		operation["requestBody"] = map[string]interface{}{
			"required": true,
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{"type": "object", "additionalProperties": true},
				},
			},
		}
		parameters, _ := operation["parameters"].([]map[string]interface{})
		for _, name := range []string{"Wechatpay-Timestamp", "Wechatpay-Nonce", "Wechatpay-Signature"} {
			parameters = append(parameters, map[string]interface{}{
				"name": name, "in": "header", "required": true,
				"schema": map[string]interface{}{"type": "string"},
			})
		}
		operation["parameters"] = parameters
	}
}

func directResponses(endpoint Endpoint, mode directResponseMode) map[string]interface{} {
	responses := map[string]interface{}{
		"400": openAPIJSONResponse("请求参数或业务校验失败", "ErrorResponse"),
		"500": openAPIJSONResponse("服务器内部错误", "ErrorResponse"),
	}
	if endpointRequiresBearerAuth(endpoint) {
		responses["401"] = openAPIJSONResponse("身份认证失败", "ErrorResponse")
		responses["403"] = openAPIJSONResponse("权限不足", "ErrorResponse")
	}
	switch mode {
	case directMemberPage:
		responses["200"] = openAPIRawResponse("授权页面或授权错误提示", map[string]interface{}{
			"text/html": openAPIMediaSchema(map[string]interface{}{"type": "string"}),
		})
		if strings.Contains(endpoint.Path, "/oauth/") {
			responses["303"] = map[string]interface{}{
				"description": "前往供应商授权页面或恢复原网站流程",
				"headers":     map[string]interface{}{"Location": map[string]interface{}{"schema": map[string]interface{}{"type": "string", "format": "uri"}}},
			}
		}
	case directMemberEvent:
		responses["200"] = openAPIRawResponse("签名通知处理成功", map[string]interface{}{
			"text/plain": openAPIMediaSchema(map[string]interface{}{"type": "string", "enum": []string{"success"}}),
		})
	case directBinary:
		responses["200"] = openAPIRawResponse("二进制安装包", map[string]interface{}{
			"application/octet-stream": openAPIMediaSchema(map[string]interface{}{"type": "string", "format": "binary"}),
		})
	case directAttachment:
		responses["200"] = openAPIRawResponse("本地附件文件", map[string]interface{}{
			"application/octet-stream": openAPIMediaSchema(map[string]interface{}{"type": "string", "format": "binary"}),
		})
	case directDownload:
		responses["200"] = openAPIRawResponse("备份文件", map[string]interface{}{
			"application/octet-stream": openAPIMediaSchema(map[string]interface{}{"type": "string", "format": "binary"}),
		})
		responses["302"] = map[string]interface{}{"description": "重定向至远程备份文件"}
	case directSSE:
		responses["200"] = openAPIRawResponse("Server-Sent Events 事件流", map[string]interface{}{
			"text/event-stream": openAPIMediaSchema(map[string]interface{}{"type": "string"}),
		})
	case directJSON:
		responses["200"] = openAPIRawResponse("请求成功", map[string]interface{}{
			"application/json": openAPIMediaSchema(map[string]interface{}{"$ref": "#/components/schemas/" + endpoint.responseSchema}),
		})
		responses["304"] = map[string]interface{}{"description": "配置未变化"}
	case directRawConfig:
		content := map[string]interface{}{
			"application/json": openAPIMediaSchema(map[string]interface{}{}),
		}
		for _, contentType := range []string{"text/plain", "application/yaml"} {
			content[contentType] = openAPIMediaSchema(map[string]interface{}{"type": "string"})
		}
		responses["200"] = openAPIRawResponse("原始格式配置", content)
		responses["304"] = map[string]interface{}{"description": "配置未变化"}
	case directPlainCallback:
		responses["200"] = openAPIRawResponse("回调处理成功", map[string]interface{}{
			"text/plain": openAPIMediaSchema(map[string]interface{}{"type": "string", "enum": []string{"success"}}),
		})
		responses["400"] = openAPIRawResponse("回调处理失败", map[string]interface{}{
			"text/plain": openAPIMediaSchema(map[string]interface{}{"type": "string", "enum": []string{"fail"}}),
		})
	case directHealth:
		body := map[string]interface{}{
			"application/json": openAPIMediaSchema(map[string]interface{}{"$ref": "#/components/schemas/" + endpoint.responseSchema}),
		}
		responses["200"] = openAPIRawResponse("检查通过", body)
		if endpoint.Path == "/api/v1/health" {
			responses["503"] = openAPIRawResponse("数据库或 Redis 不可用，正文结构与 200 相同", body)
		}
	case directJSONCallback:
		callbackSchema := map[string]interface{}{
			"type":     "object",
			"required": []string{"code", "message"},
			"properties": map[string]interface{}{
				"code":    map[string]interface{}{"type": "string"},
				"message": map[string]interface{}{"type": "string"},
			},
		}
		responses["200"] = openAPIRawResponse("回调处理结果", map[string]interface{}{
			"application/json": openAPIMediaSchema(callbackSchema),
		})
		responses["400"] = openAPIRawResponse("回调处理失败", map[string]interface{}{
			"application/json": openAPIMediaSchema(callbackSchema),
		})
	}
	return responses
}

func openAPIRawResponse(description string, content map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{"description": description, "content": content}
}

func openAPIMediaSchema(schema map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{"schema": schema}
}

func cloneSchema(schema map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{}, len(schema))
	for key, value := range schema {
		result[key] = value
	}
	return result
}

func WriteGenerated(serverRoot string) error {
	spec, err := Generate(serverRoot)
	if err != nil {
		return err
	}
	outputDir := filepath.Join(serverRoot, "..", "..", "docs", "vogo", "generated")
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outputDir, "admin-api-contract.md"), RenderMarkdown(spec), 0o644); err != nil {
		return err
	}
	openAPI, err := RenderOpenAPI(spec)
	if err != nil {
		return err
	}
	openAPI = append(openAPI, '\n')
	runtimeOutput := filepath.Join(serverRoot, "internal", "router", "admin-openapi.json")
	return os.WriteFile(runtimeOutput, openAPI, 0o644)
}

func goFiles(dir string) ([]string, error) {
	var files []string
	if err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		files = append(files, path)
		return nil
	}); err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// parseRouteBindings 从 internal/router 展开后的路由源码里取出每个 group.Bind 及其所在分组的前缀。
func parseRouteBindings(routerDir string) ([]routeBinding, error) {
	bindings, _, err := scanRouteSource(routerDir)
	return bindings, err
}

// scanRouteSource 同 parseRouteBindings，另外返回代码生成的模块挂载的分组前缀：路由源码里遍历
// admin.GeneratedRoutes() 的那一行所在的分组；没有这一行时为空串。
func scanRouteSource(routerDir string) ([]routeBinding, string, error) {
	lines, err := expandRouterSource(routerDir)
	if err != nil {
		return nil, "", err
	}
	generatedPrefix := ""
	var bindings []routeBinding
	var groups []struct {
		depth  int
		prefix string
	}
	depth := 0
	for _, line := range lines {
		lineDepth := depth + strings.Count(line, "{") - strings.Count(line, "}")
		trimmed := strings.TrimSpace(line)
		if match := groupPattern.FindStringSubmatch(trimmed); len(match) == 2 {
			prefix := joinRoute(currentPrefix(groups), match[1])
			groups = append(groups, struct {
				depth  int
				prefix string
			}{depth: lineDepth, prefix: prefix})
		}
		if match := bindPattern.FindStringSubmatch(trimmed); len(match) == 3 {
			bindings = append(bindings, routeBinding{
				Prefix:     currentPrefix(groups),
				Controller: match[1],
				Method:     match[2],
			})
		}
		if generatedRoutesPattern.MatchString(trimmed) {
			generatedPrefix = currentPrefix(groups)
		}
		depth = lineDepth
		for len(groups) > 0 && groups[len(groups)-1].depth > depth {
			groups = groups[:len(groups)-1]
		}
	}
	return bindings, generatedPrefix, nil
}

func parsePermissionRules(file string) (map[string]string, error) {
	result := map[string]string{}
	err := scanLines(file, func(line string) {
		line = strings.TrimSpace(line)
		match := permissionPattern.FindStringSubmatch(line)
		if len(match) != 4 {
			return
		}
		result[match[1]+" "+match[2]] = parsePermissionBody(match[3])
	})
	return result, err
}

func parsePermissionBody(body string) string {
	if match := codesPattern.FindStringSubmatch(body); len(match) == 2 {
		return strings.ReplaceAll(strings.ReplaceAll(match[1], `"`, ""), ", ", ",")
	}
	var parts []string
	if match := createPattern.FindStringSubmatch(body); len(match) == 2 {
		parts = append(parts, "create="+match[1])
	}
	if match := updatePattern.FindStringSubmatch(body); len(match) == 2 {
		parts = append(parts, "update="+match[1])
	}
	if len(parts) == 0 {
		return "missing"
	}
	return strings.Join(parts, "; ")
}

func permissionFor(rules map[string]string, exemptRoutes map[string]struct{}, method, routePath string) string {
	permissionPath := stripApiPrefix(normalizeRoutePath(routePath))
	if !strings.HasPrefix(permissionPath, "/admin/") {
		return "public"
	}
	key := method + " " + permissionPath
	if isPublicRoute(key) {
		return "public"
	}
	if permission := rules[key]; permission != "" {
		return permission
	}
	if _, ok := exemptRoutes[key]; ok {
		return "exempt"
	}
	return "missing"
}

func stripApiPrefix(routePath string) string {
	if routePath == "/api/v1" {
		return "/"
	}
	if strings.HasPrefix(routePath, "/api/v1/") {
		return strings.TrimPrefix(routePath, "/api/v1")
	}
	return routePath
}

func isPublicRoute(key string) bool {
	switch key {
	case "POST /admin/auth/identity/authorize",
		"POST /admin/auth/identity/callback",
		"POST /admin/auth/identity/saml/acs",
		"POST /admin/auth/identity/password",
		"GET /admin/auth/identity/providers",
		"POST /admin/auth/login",
		"POST /admin/auth/mfa/verify",
		"GET /admin/auth/forgot-password/options",
		"POST /admin/auth/forgot-password/send-code",
		"POST /admin/auth/forgot-password/reset":
		return true
	default:
		return false
	}
}

func parsePermissionExemptRoutes(file string) (map[string]struct{}, error) {
	result := map[string]struct{}{}
	inFunction := false
	braceDepth := 0
	err := scanLines(file, func(line string) {
		trimmed := strings.TrimSpace(line)
		if !inFunction {
			if strings.HasPrefix(trimmed, "func isPermissionExemptRoute(") {
				inFunction = true
				braceDepth = strings.Count(line, "{") - strings.Count(line, "}")
			}
			return
		}
		for _, match := range exemptKeyPattern.FindAllStringSubmatch(line, -1) {
			result[match[1]] = struct{}{}
		}
		braceDepth += strings.Count(line, "{") - strings.Count(line, "}")
		if braceDepth <= 0 {
			inFunction = false
		}
	})
	return result, err
}

func scanLines(file string, visit func(line string)) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		visit(scanner.Text())
	}
	return scanner.Err()
}

func currentPrefix(groups []struct {
	depth  int
	prefix string
}) string {
	if len(groups) == 0 {
		return ""
	}
	return groups[len(groups)-1].prefix
}

func joinRoute(prefix, routePath string) string {
	if routePath == "" || routePath == "/" {
		if prefix == "" {
			return "/"
		}
		return normalizeRoutePath(prefix)
	}
	return normalizeRoutePath(path.Join(prefix, routePath))
}

func normalizeRoutePath(routePath string) string {
	if routePath == "" {
		return "/"
	}
	if !strings.HasPrefix(routePath, "/") {
		routePath = "/" + routePath
	}
	if routePath != "/" {
		routePath = strings.TrimRight(routePath, "/")
	}
	return routePath
}

func escapeMarkdownCell(value string) string {
	return strings.ReplaceAll(value, "|", "\\|")
}
