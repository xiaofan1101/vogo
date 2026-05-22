package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/google/cel-go/cel"
	"github.com/google/cel-go/common/types"
	"github.com/google/cel-go/common/types/ref"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type RuleDecision string

const (
	RuleDecisionAllow     RuleDecision = "allow"
	RuleDecisionDeny      RuleDecision = "deny"
	RuleDecisionReview    RuleDecision = "review"
	RuleDecisionChallenge RuleDecision = "challenge"
)

type RuleInput struct {
	TenantId  string
	EventType string
	Path      string
	Method    string
	IP        string
	UserAgent string
	Username  string
	UserId    int64
	RiskScore int64
	Context   map[string]any
}

type RuleEvent struct {
	TenantId  string
	EventType string
	Payload   map[string]any
}

type RuleDecisionResult struct {
	Decision       RuleDecision   `json:"decision"`
	Reason         string         `json:"reason"`
	MatchedRuleIds []int64        `json:"matchedRuleIds"`
	Context        map[string]any `json:"context"`
}

type ruleRuntimeRow struct {
	Id                  int64  `json:"id"`
	TenantId            string `json:"tenant_id"`
	SetId               int64  `json:"set_id"`
	Scope               string `json:"scope"`
	Name                string `json:"name"`
	EventType           string `json:"event_type"`
	DecisionType        string `json:"decision_type"`
	Decision            string `json:"decision"`
	ConditionExpression string `json:"condition_expression"`
	Priority            int    `json:"priority"`
	StopOnMatch         bool   `json:"stop_on_match"`
}

type sRule struct{}

var ruleService = &sRule{}

func Rule() *sRule {
	return ruleService
}

func DataIntegration() *sRule {
	return ruleService
}

var ruleActionDefinitions = []v1.RuleActionDefinition{
	{ActionType: "member.add_points", ExecutorType: "member.add_points", Group: "member", Title: "增加会员积分", Description: "按 memberId 增加积分并写入积分流水", ParamSchema: map[string]string{"memberId": "int", "points": "int", "reason": "string"}, Status: 1},
	{ActionType: "member.deduct_points", ExecutorType: "member.deduct_points", Group: "member", Title: "扣减会员积分", Description: "按 memberId 扣减积分并写入积分流水", ParamSchema: map[string]string{"memberId": "int", "points": "int", "reason": "string"}, Status: 1},
	{ActionType: "member.adjust_level", ExecutorType: "member.adjust_level", Group: "member", Title: "调整会员等级", ParamSchema: map[string]string{"memberId": "int", "levelId": "int"}, Status: 1},
	{ActionType: "member.disable", ExecutorType: "member.disable", Group: "member", Title: "停用会员", ParamSchema: map[string]string{"memberId": "int", "reason": "string"}, Status: 1},
	{ActionType: "member.record_event", ExecutorType: "member.record_event", Group: "member", Title: "记录会员事件", ParamSchema: map[string]string{"memberId": "int", "event": "string"}, Status: 1},
	{ActionType: "system.notice", ExecutorType: "system.notice", Group: "system", Title: "发送通知公告", ParamSchema: map[string]string{"title": "string", "content": "string"}, Status: 1},
	{ActionType: "system.trigger_cron", ExecutorType: "system.trigger_cron", Group: "system", Title: "触发定时任务", AsyncOnly: true, ParamSchema: map[string]string{"cronId": "int", "invokeTarget": "string"}, Status: 1},
	{ActionType: "system.write_log", ExecutorType: "system.write_log", Group: "system", Title: "写系统日志", ParamSchema: map[string]string{"title": "string", "content": "string"}, Status: 1},
	{ActionType: "webhook.call", ExecutorType: "webhook.call", Group: "system", Title: "调用 HTTPS Webhook", Description: "只允许异步 HTTPS Webhook", AsyncOnly: true, ParamSchema: map[string]string{"url": "string", "method": "string", "timeoutSeconds": "int"}, Status: 1},
	{ActionType: "output.send", ExecutorType: "output.send", Group: "output", Title: "发送到输出数据源", Description: "将规则命中的告警发送到 HTTP/Kafka/飞书等输出数据源", ParamSchema: map[string]string{"outputCode": "string", "message": "string", "payload": "object"}, Status: 1},
	{ActionType: "risk.deny", ExecutorType: "risk.deny", Group: "risk", Title: "拒绝操作", ParamSchema: map[string]string{"reason": "string"}, Status: 1},
	{ActionType: "risk.review", ExecutorType: "risk.review", Group: "risk", Title: "要求审核", ParamSchema: map[string]string{"reason": "string", "queue": "string"}, Status: 1},
	{ActionType: "risk.challenge", ExecutorType: "risk.challenge", Group: "risk", Title: "要求二次校验", ParamSchema: map[string]string{"challengeType": "string"}, Status: 1},
	{ActionType: "risk.mark_risk", ExecutorType: "risk.mark_risk", Group: "risk", Title: "标记风险", ParamSchema: map[string]string{"riskScore": "int", "riskLevel": "string"}, Status: 1},
	{ActionType: "security.block_ip", ExecutorType: "security.block_ip", Group: "security", Title: "封禁 IP", Description: "按 ip/sourceIp 封禁来源 IP", ParamSchema: map[string]string{"ip": "string", "reason": "string", "expiresMinutes": "int"}, Status: 1},
	{ActionType: "security.lock_account", ExecutorType: "security.lock_account", Group: "security", Title: "锁定账号", ParamSchema: map[string]string{"username": "string", "userId": "int", "reason": "string", "expiresMinutes": "int"}, Status: 1},
	{ActionType: "security.kick_session", ExecutorType: "security.kick_session", Group: "security", Title: "踢出在线会话", ParamSchema: map[string]string{"userId": "int", "sessionId": "string"}, Status: 1},
	{ActionType: "security.force_password_change", ExecutorType: "security.force_password_change", Group: "security", Title: "强制改密", ParamSchema: map[string]string{"userId": "int", "username": "string"}, Status: 1},
	{ActionType: "security.alert", ExecutorType: "security.alert", Group: "security", Title: "发送安全告警", ParamSchema: map[string]string{"level": "string", "message": "string"}, Status: 1},
	{ActionType: "security.raise_risk", ExecutorType: "security.raise_risk", Group: "security", Title: "提升风险等级", ParamSchema: map[string]string{"riskScore": "int", "riskLevel": "string"}, Status: 1},
	{ActionType: "security.write_event", ExecutorType: "security.write_event", Group: "security", Title: "写安全事件", ParamSchema: map[string]string{"attackType": "string", "riskLevel": "string", "riskScore": "int"}, Status: 1},
}

var allowedRuleActionSet = func() map[string]struct{} {
	result := make(map[string]struct{}, len(ruleActionDefinitions))
	for _, item := range ruleActionDefinitions {
		result[item.ActionType] = struct{}{}
	}
	return result
}()

var baseRuleFields = []v1.DataIntegrationFieldItem{
	{Name: "tenantId", Type: "string", Title: "租户ID"},
	{Name: "eventType", Type: "string", Title: "事件模型"},
	{Name: "path", Type: "string", Title: "请求路径"},
	{Name: "method", Type: "string", Title: "请求方法"},
	{Name: "ip", Type: "string", Title: "来源IP"},
	{Name: "sourceIp", Type: "string", Title: "来源IP"},
	{Name: "userAgent", Type: "string", Title: "User-Agent"},
	{Name: "username", Type: "string", Title: "账号"},
	{Name: "attackType", Type: "string", Title: "攻击类型"},
	{Name: "riskLevel", Type: "string", Title: "风险等级"},
	{Name: "decision", Type: "string", Title: "决策"},
	{Name: "riskScore", Type: "int", Title: "风险分"},
	{Name: "status", Type: "int", Title: "状态"},
	{Name: "errorCode", Type: "int", Title: "错误码"},
	{Name: "count", Type: "int", Title: "窗口计数"},
	{Name: "userId", Type: "int", Title: "用户ID"},
	{Name: "success", Type: "bool", Title: "是否成功"},
	{Name: "payload", Type: "object", Title: "原始上下文"},
	{Name: "data", Type: "object", Title: "数据别名"},
}

func evaluateRuleExpression(expression string, vars map[string]any) (bool, error) {
	return evaluateRuleExpressionWithFields(expression, vars, nil)
}

func evaluateRuleExpressionWithFields(expression string, vars map[string]any, fields []v1.DataIntegrationFieldItem) (bool, error) {
	expression = strings.TrimSpace(expression)
	if expression == "" {
		expression = "true"
	}
	envOptions := buildRuleEnvOptions(fields)
	env, err := cel.NewEnv(envOptions...)
	if err != nil {
		return false, err
	}
	ast, issues := env.Compile(expression)
	if issues != nil && issues.Err() != nil {
		return false, issues.Err()
	}
	if !ast.OutputType().IsExactType(cel.BoolType) {
		return false, fmt.Errorf("CEL 表达式必须返回 bool")
	}
	program, err := env.Program(ast)
	if err != nil {
		return false, err
	}
	out, _, err := program.Eval(buildRuleActivation(vars, fields))
	if err != nil {
		return false, err
	}
	matched, ok := out.Value().(bool)
	if !ok {
		return false, fmt.Errorf("CEL 表达式执行结果不是 bool")
	}
	return matched, nil
}

func buildRuleEnvOptions(fields []v1.DataIntegrationFieldItem) []cel.EnvOption {
	merged := mergeRuleFields(fields)
	options := make([]cel.EnvOption, 0, len(merged)+1)
	for _, field := range merged {
		if field.Name == "" {
			continue
		}
		options = append(options, cel.Variable(field.Name, ruleCelType(field.Type)))
	}
	return append(options, ruleCelIpInCidrFunction())
}

func ruleCelIpInCidrFunction() cel.EnvOption {
	return cel.Function("ipInCidr",
		cel.Overload("ip_in_cidr_string_string",
			[]*cel.Type{cel.StringType, cel.StringType},
			cel.BoolType,
			cel.BinaryBinding(func(lhs, rhs ref.Val) ref.Val {
				return types.Bool(ruleIpInCidr(fmt.Sprint(lhs.Value()), fmt.Sprint(rhs.Value())))
			}),
		),
	)
}

func ruleIpInCidr(ipValue, cidrValue string) bool {
	ip := net.ParseIP(strings.TrimSpace(ipValue))
	if ip == nil {
		return false
	}
	_, network, err := net.ParseCIDR(strings.TrimSpace(cidrValue))
	if err != nil {
		return false
	}
	return network.Contains(ip)
}

func mergeRuleFields(fields []v1.DataIntegrationFieldItem) []v1.DataIntegrationFieldItem {
	seen := map[string]struct{}{}
	merged := make([]v1.DataIntegrationFieldItem, 0, len(baseRuleFields)+len(fields))
	for _, field := range append(baseRuleFields, fields...) {
		name := strings.TrimSpace(field.Name)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		field.Name = name
		seen[name] = struct{}{}
		merged = append(merged, field)
	}
	return merged
}

func ruleCelType(fieldType string) *cel.Type {
	switch strings.ToLower(strings.TrimSpace(fieldType)) {
	case "int", "integer", "long":
		return cel.IntType
	case "number", "float", "double", "decimal":
		return cel.DynType
	case "bool", "boolean":
		return cel.BoolType
	case "object", "array", "json", "dyn":
		return cel.DynType
	default:
		return cel.StringType
	}
}

func buildRuleActivation(vars map[string]any, fields []v1.DataIntegrationFieldItem) map[string]any {
	activation := map[string]any{}
	mergedFields := mergeRuleFields(fields)
	for _, field := range mergedFields {
		activation[field.Name] = defaultRuleFieldValue(field)
	}
	for _, field := range mergedFields {
		if strings.TrimSpace(field.JsonPath) == "" {
			continue
		}
		if value, ok := ruleJsonPathValue(vars, field.JsonPath); ok {
			activation[field.Name] = convertRuleFieldValue(value, field.Type)
		}
	}
	for key, value := range vars {
		if _, ok := activation[key]; !ok {
			continue
		}
		activation[key] = convertRuleFieldValue(value, findRuleFieldType(key, fields))
	}
	return activation
}

func findRuleFieldType(name string, fields []v1.DataIntegrationFieldItem) string {
	for _, field := range mergeRuleFields(fields) {
		if field.Name == name {
			return field.Type
		}
	}
	return ""
}

func defaultRuleFieldValue(field v1.DataIntegrationFieldItem) any {
	if field.Default != nil {
		return convertRuleFieldValue(field.Default, field.Type)
	}
	switch strings.ToLower(strings.TrimSpace(field.Type)) {
	case "int", "integer", "long":
		return int64(0)
	case "number", "float", "double", "decimal":
		return float64(0)
	case "bool", "boolean":
		return false
	case "object", "array", "json", "dyn":
		return map[string]any{}
	default:
		return ""
	}
}

func convertRuleFieldValue(value any, fieldType string) any {
	switch strings.ToLower(strings.TrimSpace(fieldType)) {
	case "int", "integer", "long":
		return toInt64(value)
	case "number", "float", "double", "decimal":
		return toFloat64(value)
	case "bool", "boolean":
		return toBool(value)
	case "object", "array", "json", "dyn":
		return value
	default:
		return fmt.Sprint(value)
	}
}

func toInt64(value any) int64 {
	switch v := value.(type) {
	case int:
		return int64(v)
	case int32:
		return int64(v)
	case int64:
		return v
	case float64:
		return int64(v)
	case json.Number:
		n, _ := v.Int64()
		return n
	default:
		var n int64
		_, _ = fmt.Sscan(fmt.Sprint(value), &n)
		return n
	}
}

func toFloat64(value any) float64 {
	switch v := value.(type) {
	case int:
		return float64(v)
	case int32:
		return float64(v)
	case int64:
		return float64(v)
	case float32:
		return float64(v)
	case float64:
		return v
	case json.Number:
		n, _ := v.Float64()
		return n
	default:
		var n float64
		_, _ = fmt.Sscan(fmt.Sprint(value), &n)
		return n
	}
}

func toBool(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(v, "true") || v == "1"
	default:
		return false
	}
}

func isAllowedRuleAction(actionType string) bool {
	_, ok := allowedRuleActionSet[strings.TrimSpace(actionType)]
	return ok
}

func isAllowedDataIntegrationSourceType(sourceType string) bool {
	switch strings.ToLower(strings.TrimSpace(sourceType)) {
	case "http", "kafka", "s3", "log", "manual":
		return true
	default:
		return false
	}
}

func isAllowedDataIntegrationOutputSourceType(outputType string) bool {
	switch strings.ToLower(strings.TrimSpace(outputType)) {
	case "http", "kafka", "feishu", "lark", "log", "s3", "elasticsearch", "opensearch", "splunk":
		return true
	default:
		return false
	}
}

func signFeishuBot(timestamp, secret string) string {
	stringToSign := timestamp + "\n" + secret
	mac := hmac.New(sha256.New, []byte(stringToSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func findRuleActionDefinition(actionType string) (v1.RuleActionDefinition, bool) {
	actionType = strings.TrimSpace(actionType)
	for _, item := range ruleActionDefinitions {
		if item.ActionType == actionType {
			return item, true
		}
	}
	return v1.RuleActionDefinition{}, false
}

func ruleActionDefinitionEnabled(definition v1.RuleActionDefinition) bool {
	return strings.TrimSpace(definition.ActionType) != "" && definition.Status != 0
}

func ruleActionExecutorAllowed(definition v1.RuleActionDefinition) bool {
	switch strings.TrimSpace(definition.ExecutorType) {
	case "risk.deny", "risk.review", "risk.challenge", "risk.mark_risk", "security.alert", "security.raise_risk",
		"security.kick_session", "member.record_event", "system.notice", "system.trigger_cron", "webhook.call",
		"output.send", "security.block_ip", "security.lock_account", "security.force_password_change",
		"security.write_event", "system.write_log", "member.add_points", "member.deduct_points",
		"member.adjust_level", "member.disable":
		return true
	default:
		return false
	}
}

func defaultDataIntegrationFieldTemplates() v1.DataIntegrationFieldTemplateListRes {
	return v1.DataIntegrationFieldTemplateListRes{
		{
			EventType: "security.request",
			Title:     "后台请求安全检测",
			Fields: []v1.DataIntegrationFieldItem{
				{Name: "tenantId", Type: "string", Title: "租户ID"},
				{Name: "path", Type: "string", Title: "请求路径"},
				{Name: "method", Type: "string", Title: "请求方法"},
				{Name: "ip", Type: "string", Title: "来源IP"},
				{Name: "sourceIp", Type: "string", Title: "来源IP"},
				{Name: "userAgent", Type: "string", Title: "User-Agent"},
				{Name: "attackType", Type: "string", Title: "攻击类型"},
				{Name: "riskLevel", Type: "string", Title: "风险等级"},
				{Name: "riskScore", Type: "int", Title: "风险分"},
				{Name: "count", Type: "int", Title: "窗口计数"},
			},
			Examples: []map[string]any{{"tenantId": "default", "path": "/api/v1/admin/member/list", "sourceIp": "127.0.0.1", "riskScore": 90, "attackType": "sql_injection_probe"}},
			Status:   1,
		},
		{
			EventType: "data.ingest",
			Title:     "通用数据接入",
			Fields: []v1.DataIntegrationFieldItem{
				{Name: "tenantId", Type: "string", Title: "租户ID"},
				{Name: "sourceCode", Type: "string", Title: "数据输入编码"},
				{Name: "sourceType", Type: "string", Title: "数据输入类型"},
				{Name: "payload", Type: "object", Title: "接入数据"},
				{Name: "data", Type: "object", Title: "接入数据别名"},
			},
			Examples: []map[string]any{{"tenantId": "default", "sourceCode": "risk-http", "sourceType": "http", "payload": map[string]any{"amount": 1000, "ip": "127.0.0.1"}}},
			Status:   1,
		},
	}
}

func filterDefaultDataIntegrationFieldTemplates(req *v1.DataIntegrationFieldTemplateListReq) v1.DataIntegrationFieldTemplateListRes {
	items := defaultDataIntegrationFieldTemplates()
	if req == nil || (req.EventType == "" && req.Keyword == "" && req.Status < 0) {
		return items
	}
	filtered := v1.DataIntegrationFieldTemplateListRes{}
	for _, item := range items {
		if req.EventType != "" && item.EventType != req.EventType {
			continue
		}
		if req.Keyword != "" && !strings.Contains(strings.ToLower(item.EventType+" "+item.Title), strings.ToLower(req.Keyword)) {
			continue
		}
		if req.Status >= 0 && item.Status != req.Status {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func (s *sRule) loadActionDefinitions(ctx context.Context, where string, args ...interface{}) (v1.RuleActionListRes, error) {
	var rows []struct {
		Id           int64  `json:"id"`
		TenantId     string `json:"tenant_id"`
		Scope        string `json:"scope"`
		ActionType   string `json:"action_type"`
		ExecutorType string `json:"executor_type"`
		Group        string `json:"action_group"`
		Title        string `json:"title"`
		Description  string `json:"description"`
		AsyncOnly    bool   `json:"async_only"`
		ParamSchema  string `json:"param_schema"`
		ConfigSchema string `json:"config_schema"`
		Status       int    `json:"status"`
		Remark       string `json:"remark"`
		CreatedAt    string `json:"created_at"`
	}
	if err := g.DB().Ctx(ctx).Raw(fmt.Sprintf(`
		SELECT id, tenant_id, scope, action_type, executor_type, action_group, title, description, async_only,
		       param_schema::text AS param_schema, config_schema::text AS config_schema, status, remark, created_at
		  FROM sys_rule_action_definition
		 WHERE %s
		 ORDER BY action_group ASC, action_type ASC, id ASC`, where), args...).Scan(&rows); err != nil {
		return nil, err
	}
	items := make(v1.RuleActionListRes, 0, len(rows))
	for _, row := range rows {
		items = append(items, v1.RuleActionDefinition{
			Id: row.Id, TenantId: row.TenantId, Scope: row.Scope, ActionType: row.ActionType, ExecutorType: row.ExecutorType,
			Group: row.Group, Title: row.Title, Description: row.Description, AsyncOnly: row.AsyncOnly,
			ParamSchema: parseRuleStringMap(row.ParamSchema), ConfigSchema: parseRuleConfig(row.ConfigSchema),
			Status: row.Status, Remark: row.Remark, CreatedAt: row.CreatedAt,
		})
	}
	return items, nil
}

func (s *sRule) loadActionDefinition(ctx context.Context, tenantId, actionType string) (v1.RuleActionDefinition, bool, error) {
	items, err := s.loadActionDefinitions(ctx,
		"deleted_at IS NULL AND status=1 AND action_type=$1 AND ((scope='platform' AND tenant_id='default') OR tenant_id=$2)",
		strings.TrimSpace(actionType), tenantId,
	)
	if err != nil {
		if item, ok := findRuleActionDefinition(actionType); ok {
			return item, true, nil
		}
		return v1.RuleActionDefinition{}, false, err
	}
	for _, item := range items {
		if ruleActionDefinitionEnabled(item) && ruleActionExecutorAllowed(item) {
			return item, true, nil
		}
	}
	return v1.RuleActionDefinition{}, false, nil
}

func (s *sRule) eventFields(ctx context.Context, eventType string) []v1.DataIntegrationFieldItem {
	items, err := s.FieldTemplates(ctx, &v1.DataIntegrationFieldTemplateListReq{EventType: eventType, Status: 1})
	if err != nil || len(items) == 0 {
		return nil
	}
	return items[0].Fields
}

func ruleAppliesToTenant(scope, ruleTenantId, currentTenantId string) bool {
	switch strings.TrimSpace(scope) {
	case "platform":
		return ruleTenantId == "default"
	case "tenant", "":
		return ruleTenantId == currentTenantId
	default:
		return false
	}
}

func (s *sRule) SetList(ctx context.Context, req *v1.RuleSetListReq) (*v1.RuleSetListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "rs.deleted_at IS NULL AND ((rs.scope='platform' AND rs.tenant_id='default') OR rs.tenant_id=$1)"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.Keyword != "" {
		where += fmt.Sprintf(" AND (rs.name ILIKE $%d OR rs.code ILIKE $%d)", argIdx, argIdx)
		args = append(args, "%"+strings.TrimSpace(req.Keyword)+"%")
		argIdx++
	}
	if req.Scene != "" {
		where += fmt.Sprintf(" AND rs.scene = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.Scene))
		argIdx++
	}
	if req.Status >= 0 {
		where += fmt.Sprintf(" AND rs.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	creatorJoin := buildCreatorDataScopeJoin("rs", "creator")
	dataScopeCondition, dataScopeArgs, nextIdx := buildPlatformAwareCreatorDataScopeCondition("rs", "creator", dataScope, argIdx)
	where += dataScopeCondition
	args = append(args, dataScopeArgs...)
	argIdx = nextIdx
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_rule_set rs"+creatorJoin+" WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT rs.id, rs.tenant_id, rs.scope, rs.name, rs.code, rs.scene, rs.status, rs.sort, rs.remark, rs.created_at
		  FROM sys_rule_set rs
		  `+creatorJoin+`
		 WHERE %s
		 ORDER BY rs.sort ASC, rs.created_at DESC, rs.id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var items []v1.RuleSetItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.RuleSetItem{}
	}
	return &v1.RuleSetListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) SetEdit(ctx context.Context, req *v1.RuleSetEditReq) (*v1.RuleSetEditRes, error) {
	currentTenantId := tenantIdFromContext(ctx)
	tenantId := currentTenantId
	if req.Scope == "" {
		req.Scope = "tenant"
	}
	if req.Scope == "platform" {
		if currentTenantId != "default" {
			return nil, gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "只有平台租户可以维护平台规则集")
		}
		tenantId = "default"
	}
	if req.Scope != "tenant" && req.Scope != "platform" {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "规则集作用域无效")
	}
	if req.Scene == "" {
		req.Scene = "risk"
	}
	id := req.Id
	if id > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "sys_rule_set", "rs", id); err != nil {
			return nil, err
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx, `
			UPDATE sys_rule_set
			   SET scope=$1, name=$2, code=$3, scene=$4, status=$5, sort=$6, remark=$7,
			       updated_by=$8, updated_at=NOW()
			 WHERE id=$9 AND tenant_id=$10 AND deleted_at IS NULL`,
			req.Scope, req.Name, req.Code, req.Scene, req.Status, req.Sort, req.Remark, userIdFromContext(ctx), id, tenantId,
		)
		return &v1.RuleSetEditRes{Id: id}, err
	}
	id = utility.GenID()
	_, err := g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO sys_rule_set
		    (id, tenant_id, scope, name, code, scene, status, sort, remark, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NOW())`,
		id, tenantId, req.Scope, req.Name, req.Code, req.Scene, req.Status, req.Sort, req.Remark, userIdFromContext(ctx),
	)
	return &v1.RuleSetEditRes{Id: id}, err
}

func (s *sRule) SetDelete(ctx context.Context, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	now := time.Now()
	for _, id := range ids {
		if err := checkCreatorDataScopeAccess(ctx, "sys_rule_set", "rs", id); err != nil {
			return err
		}
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE sys_rule_set SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userIdFromContext(ctx), now, id, tenantId,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *sRule) SetSetStatus(ctx context.Context, id int64, status int) error {
	if err := checkCreatorDataScopeAccess(ctx, "sys_rule_set", "rs", id); err != nil {
		return err
	}
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE sys_rule_set SET status=$1, updated_by=$2, updated_at=NOW() WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
		status, userIdFromContext(ctx), id, tenantIdFromContext(ctx),
	)
	return err
}

func (s *sRule) DataSourceList(ctx context.Context, req *v1.DataIntegrationSourceListReq) (*v1.DataIntegrationSourceListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "ds.tenant_id = $1 AND ds.deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.Keyword != "" {
		where += fmt.Sprintf(" AND (ds.name ILIKE $%d OR ds.code ILIKE $%d)", argIdx, argIdx)
		args = append(args, "%"+strings.TrimSpace(req.Keyword)+"%")
		argIdx++
	}
	if req.SourceType != "" {
		where += fmt.Sprintf(" AND ds.source_type = $%d", argIdx)
		args = append(args, strings.ToLower(strings.TrimSpace(req.SourceType)))
		argIdx++
	}
	if req.Status >= 0 {
		where += fmt.Sprintf(" AND ds.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	creatorJoin := buildCreatorDataScopeJoin("ds", "creator")
	dataScopeCondition, dataScopeArgs, nextIdx := buildCreatorDataScopeCondition("creator", dataScope, argIdx)
	where += dataScopeCondition
	args = append(args, dataScopeArgs...)
	argIdx = nextIdx
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_data_integration_source ds"+creatorJoin+" WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT ds.id, ds.tenant_id, ds.name, ds.code, ds.source_type, ds.config::text AS config, ds.status, ds.remark, ds.created_at
		  FROM sys_data_integration_source ds
		  `+creatorJoin+`
		 WHERE %s
		 ORDER BY ds.created_at DESC, ds.id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var rows []struct {
		Id         int64  `json:"id"`
		TenantId   string `json:"tenant_id"`
		Name       string `json:"name"`
		Code       string `json:"code"`
		SourceType string `json:"source_type"`
		Config     string `json:"config"`
		Status     int    `json:"status"`
		Remark     string `json:"remark"`
		CreatedAt  string `json:"created_at"`
	}
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]v1.DataIntegrationSourceItem, 0, len(rows))
	for _, row := range rows {
		config := maskRuleEndpointConfig(parseRuleConfig(row.Config))
		items = append(items, v1.DataIntegrationSourceItem{
			Id: row.Id, TenantId: row.TenantId, Name: row.Name, Code: row.Code, SourceType: row.SourceType,
			Config: config, Status: row.Status, Remark: row.Remark, CreatedAt: row.CreatedAt,
		})
	}
	return &v1.DataIntegrationSourceListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) DataSourceEdit(ctx context.Context, req *v1.DataIntegrationSourceEditReq) (*v1.DataIntegrationSourceEditRes, error) {
	sourceType := strings.ToLower(strings.TrimSpace(req.SourceType))
	if !isAllowedDataIntegrationSourceType(sourceType) {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "数据输入类型无效")
	}
	config := req.Config
	id := req.Id
	if id > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "sys_data_integration_source", "ds", id); err != nil {
			return nil, err
		}
		current, err := s.loadRuleEndpointConfig(ctx, "sys_data_integration_source", id, tenantIdFromContext(ctx))
		if err != nil {
			return nil, normalizeRuleEndpointConfigLoadError(err, "数据输入")
		}
		config = mergeMaskedRuleEndpointConfig(current, config)
	}
	encryptedConfig, err := encryptRuleEndpointConfig(config, ruleConfigAesKey(ctx))
	if err != nil {
		return nil, err
	}
	configJSON := encodeRuleConfig(encryptedConfig)
	if id > 0 {
		_, err := g.DB().Ctx(ctx).Exec(ctx, `
			UPDATE sys_data_integration_source
			   SET name=$1, code=$2, source_type=$3, config=CAST($4 AS jsonb), status=$5, remark=$6,
			       updated_by=$7, updated_at=NOW()
			 WHERE id=$8 AND tenant_id=$9 AND deleted_at IS NULL`,
			req.Name, req.Code, sourceType, configJSON, req.Status, req.Remark, userIdFromContext(ctx), id, tenantIdFromContext(ctx),
		)
		if err != nil {
			return nil, err
		}
		DataIntegrationRunner().RefreshNow(ctx)
		return &v1.DataIntegrationSourceEditRes{Id: id}, nil
	}
	id = utility.GenID()
	_, err = g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO sys_data_integration_source
		    (id, tenant_id, name, code, source_type, config, status, remark, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,CAST($6 AS jsonb),$7,$8,$9,NOW())`,
		id, tenantIdFromContext(ctx), req.Name, req.Code, sourceType, configJSON, req.Status, req.Remark, userIdFromContext(ctx),
	)
	if err != nil {
		return nil, err
	}
	DataIntegrationRunner().RefreshNow(ctx)
	return &v1.DataIntegrationSourceEditRes{Id: id}, nil
}

func (s *sRule) DataSourceDelete(ctx context.Context, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	now := time.Now()
	for _, id := range ids {
		if err := checkCreatorDataScopeAccess(ctx, "sys_data_integration_source", "ds", id); err != nil {
			return err
		}
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE sys_data_integration_source SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userIdFromContext(ctx), now, id, tenantId,
		); err != nil {
			return err
		}
	}
	DataIntegrationRunner().RefreshNow(ctx)
	return nil
}

func (s *sRule) SetDataSourceStatus(ctx context.Context, id int64, status int) error {
	if err := checkCreatorDataScopeAccess(ctx, "sys_data_integration_source", "ds", id); err != nil {
		return err
	}
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE sys_data_integration_source SET status=$1, updated_by=$2, updated_at=NOW() WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
		status, userIdFromContext(ctx), id, tenantIdFromContext(ctx),
	)
	if err != nil {
		return err
	}
	DataIntegrationRunner().RefreshNow(ctx)
	return nil
}

func (s *sRule) DataSourceTest(ctx context.Context, req *v1.DataIntegrationSourceTestReq) (*v1.DataIntegrationSourceTestRes, error) {
	sourceType := strings.ToLower(strings.TrimSpace(req.SourceType))
	if !isAllowedDataIntegrationSourceType(sourceType) {
		return &v1.DataIntegrationSourceTestRes{Success: false, Message: "数据输入类型无效"}, nil
	}
	if err := validateDataSourceConfig(sourceType, req.Config); err != nil {
		return &v1.DataIntegrationSourceTestRes{Success: false, Message: err.Error()}, nil
	}
	return &v1.DataIntegrationSourceTestRes{Success: true, Message: "配置格式有效"}, nil
}

type ruleEndpointMeta struct {
	Id           int64  `json:"id"`
	Code         string `json:"code"`
	EndpointType string `json:"endpoint_type"`
}

func (s *sRule) loadDataIntegrationSourceMeta(ctx context.Context, sourceId int64) (ruleEndpointMeta, error) {
	var row ruleEndpointMeta
	err := g.DB().Ctx(ctx).Raw(
		`SELECT id, code, source_type AS endpoint_type
		   FROM sys_data_integration_source
		  WHERE id=$1 AND tenant_id=$2 AND status=1 AND deleted_at IS NULL`,
		sourceId, tenantIdFromContext(ctx),
	).Scan(&row)
	if err != nil {
		if isNoRowsError(err) {
			return row, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "数据输入不存在或已停用")
		}
		return row, err
	}
	if row.Id == 0 {
		return row, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "数据输入不存在或已停用")
	}
	return row, nil
}

func (s *sRule) loadDataIntegrationOutputSourceMeta(ctx context.Context, sinkId int64) (ruleEndpointMeta, error) {
	var row ruleEndpointMeta
	err := g.DB().Ctx(ctx).Raw(
		`SELECT id, code, sink_type AS endpoint_type
		   FROM sys_data_integration_output_source
		  WHERE id=$1 AND tenant_id=$2 AND status=1 AND deleted_at IS NULL`,
		sinkId, tenantIdFromContext(ctx),
	).Scan(&row)
	if err != nil {
		if isNoRowsError(err) {
			return row, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "数据输出不存在或已停用")
		}
		return row, err
	}
	if row.Id == 0 {
		return row, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "数据输出不存在或已停用")
	}
	return row, nil
}

func (s *sRule) CleanTaskList(ctx context.Context, req *v1.DataIntegrationCleanTaskListReq) (*v1.DataIntegrationCleanTaskListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "t.tenant_id = $1 AND t.deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2
	var err error
	where, args, argIdx = appendDataIntegrationCleanTaskFilters(where, args, argIdx, dataIntegrationCleanTaskOperationFilter{
		Keyword:      req.Keyword,
		SourceId:     req.SourceId,
		SourceType:   req.SourceType,
		Topic:        req.Topic,
		GroupId:      req.GroupId,
		Broker:       req.Broker,
		Username:     req.Username,
		Bucket:       req.Bucket,
		Prefix:       req.Prefix,
		Path:         req.Path,
		FilterStatus: req.Status,
	})
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	creatorJoin := buildCreatorDataScopeJoin("t", "creator")
	dataScopeCondition, dataScopeArgs, nextIdx := buildCreatorDataScopeCondition("creator", dataScope, argIdx)
	where += dataScopeCondition
	args = append(args, dataScopeArgs...)
	argIdx = nextIdx
	totalVal, err := g.DB().Ctx(ctx).Raw(`
		SELECT COUNT(*)
		  FROM sys_data_integration_clean_task t
		  `+creatorJoin+`
		  LEFT JOIN sys_data_integration_source s ON s.id=t.source_id AND s.tenant_id=t.tenant_id AND s.deleted_at IS NULL
		 WHERE `+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT t.id, t.tenant_id, t.source_id, COALESCE(s.code,'') AS source_code, COALESCE(s.source_type,'') AS source_type,
		       t.name, t.code, t.event_type, t.config::text AS config,
		       t.clean_enabled, t.clean_config::text AS clean_config, t.clean_error_policy, t.dispatch_config::text AS dispatch_config,
		       t.status, t.remark, t.created_at
		  FROM sys_data_integration_clean_task t
		  `+creatorJoin+`
		  LEFT JOIN sys_data_integration_source s ON s.id=t.source_id AND s.tenant_id=t.tenant_id AND s.deleted_at IS NULL
		 WHERE %s
		 ORDER BY t.created_at DESC, t.id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var rows []struct {
		Id               int64  `json:"id"`
		TenantId         string `json:"tenant_id"`
		SourceId         int64  `json:"source_id"`
		SourceCode       string `json:"source_code"`
		SourceType       string `json:"source_type"`
		Name             string `json:"name"`
		Code             string `json:"code"`
		EventType        string `json:"event_type"`
		Config           string `json:"config"`
		CleanEnabled     bool   `json:"clean_enabled"`
		CleanConfig      string `json:"clean_config"`
		CleanErrorPolicy string `json:"clean_error_policy"`
		DispatchConfig   string `json:"dispatch_config"`
		Status           int    `json:"status"`
		Remark           string `json:"remark"`
		CreatedAt        string `json:"created_at"`
	}
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]v1.DataIntegrationCleanTaskItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, v1.DataIntegrationCleanTaskItem{
			Id: row.Id, TenantId: row.TenantId, SourceId: row.SourceId, SourceCode: row.SourceCode, SourceType: row.SourceType,
			Name: row.Name, Code: row.Code, EventType: row.EventType, Config: maskRuleEndpointConfig(parseRuleConfig(row.Config)),
			CleanEnabled: row.CleanEnabled, CleanConfig: parseRuleConfig(row.CleanConfig), CleanErrorPolicy: row.CleanErrorPolicy,
			DispatchConfig: parseRuleConfig(row.DispatchConfig),
			Status:         row.Status, Remark: row.Remark, CreatedAt: row.CreatedAt,
		})
	}
	return &v1.DataIntegrationCleanTaskListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) CleanTaskEdit(ctx context.Context, req *v1.DataIntegrationCleanTaskEditReq) (*v1.DataIntegrationCleanTaskEditRes, error) {
	if err := checkCreatorDataScopeAccess(ctx, "sys_data_integration_source", "ds", req.SourceId); err != nil {
		return nil, err
	}
	source, err := s.loadDataIntegrationSourceMeta(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	if err := validateDataIntegrationCleanTaskConfig(source.EndpointType, req.Config); err != nil {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), err.Error())
	}
	cleanConfig := req.CleanConfig
	if cleanConfig == nil {
		cleanConfig = map[string]any{}
	}
	cleanErrorPolicy := normalizeRuleCleanErrorPolicy(req.CleanErrorPolicy)
	if err := validateRuleCleanConfig(cleanConfig); err != nil {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), err.Error())
	}
	dispatchConfig := normalizeRuleDispatchConfig(req.DispatchConfig)
	if err := validateRuleDispatchConfig(dispatchConfig); err != nil {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), err.Error())
	}
	config := req.Config
	id := req.Id
	if id > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "sys_data_integration_clean_task", "t", id); err != nil {
			return nil, err
		}
		current, err := s.loadRuleEndpointConfig(ctx, "sys_data_integration_clean_task", id, tenantIdFromContext(ctx))
		if err != nil {
			return nil, normalizeRuleEndpointConfigLoadError(err, "数据清洗")
		}
		config = mergeMaskedRuleEndpointConfig(current, config)
	}
	encryptedConfig, err := encryptRuleEndpointConfig(config, ruleConfigAesKey(ctx))
	if err != nil {
		return nil, err
	}
	configJSON := encodeRuleConfig(encryptedConfig)
	cleanConfigJSON := encodeRuleConfig(cleanConfig)
	dispatchConfigJSON := encodeRuleConfig(dispatchConfig)
	eventType := strings.TrimSpace(req.EventType)
	if eventType == "" {
		eventType = "custom.event"
	}
	if id > 0 {
		_, err := g.DB().Ctx(ctx).Exec(ctx, `
			UPDATE sys_data_integration_clean_task
			   SET source_id=$1, name=$2, code=$3, event_type=$4, config=CAST($5 AS jsonb),
			       clean_enabled=$6, clean_config=CAST($7 AS jsonb), clean_error_policy=$8, dispatch_config=CAST($9 AS jsonb),
			       status=$10, remark=$11, updated_by=$12, updated_at=NOW()
			 WHERE id=$13 AND tenant_id=$14 AND deleted_at IS NULL`,
			req.SourceId, req.Name, req.Code, eventType, configJSON, req.CleanEnabled, cleanConfigJSON, cleanErrorPolicy, dispatchConfigJSON,
			req.Status, req.Remark, userIdFromContext(ctx), id, tenantIdFromContext(ctx),
		)
		if err != nil {
			return nil, err
		}
		DataIntegrationRunner().RefreshNow(ctx)
		return &v1.DataIntegrationCleanTaskEditRes{Id: id}, nil
	}
	id = utility.GenID()
	_, err = g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO sys_data_integration_clean_task
		    (id, tenant_id, source_id, name, code, event_type, config, clean_enabled, clean_config, clean_error_policy, dispatch_config, status, remark, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,CAST($7 AS jsonb),$8,CAST($9 AS jsonb),$10,CAST($11 AS jsonb),$12,$13,$14,NOW())`,
		id, tenantIdFromContext(ctx), req.SourceId, req.Name, req.Code, eventType, configJSON,
		req.CleanEnabled, cleanConfigJSON, cleanErrorPolicy, dispatchConfigJSON, req.Status, req.Remark, userIdFromContext(ctx),
	)
	if err != nil {
		return nil, err
	}
	DataIntegrationRunner().RefreshNow(ctx)
	return &v1.DataIntegrationCleanTaskEditRes{Id: id}, nil
}

type dataIntegrationCleanTaskOperationFilter struct {
	Ids          []int64
	All          bool
	Keyword      string
	SourceId     int64
	SourceType   string
	Topic        string
	GroupId      string
	Broker       string
	Username     string
	Bucket       string
	Prefix       string
	Path         string
	FilterStatus int
}

func appendDataIntegrationCleanTaskFilters(where string, args []interface{}, argIdx int, filter dataIntegrationCleanTaskOperationFilter) (string, []interface{}, int) {
	addILike := func(expression string, value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		where += fmt.Sprintf(" AND %s ILIKE $%d", expression, argIdx)
		args = append(args, "%"+value+"%")
		argIdx++
	}
	if strings.TrimSpace(filter.Keyword) != "" {
		where += fmt.Sprintf(" AND (t.name ILIKE $%d OR t.code ILIKE $%d OR COALESCE(s.name,'') ILIKE $%d OR COALESCE(s.code,'') ILIKE $%d)", argIdx, argIdx, argIdx, argIdx)
		args = append(args, "%"+strings.TrimSpace(filter.Keyword)+"%")
		argIdx++
	}
	if filter.SourceId > 0 {
		where += fmt.Sprintf(" AND t.source_id = $%d", argIdx)
		args = append(args, filter.SourceId)
		argIdx++
	}
	if strings.TrimSpace(filter.SourceType) != "" {
		where += fmt.Sprintf(" AND COALESCE(s.source_type, '') = $%d", argIdx)
		args = append(args, strings.ToLower(strings.TrimSpace(filter.SourceType)))
		argIdx++
	}
	addILike("COALESCE(t.config->>'topic','')", filter.Topic)
	addILike("COALESCE(t.config->>'groupId','')", filter.GroupId)
	addILike("COALESCE(s.config::text,'')", filter.Broker)
	addILike("COALESCE(s.config->>'username','')", filter.Username)
	addILike("COALESCE(t.config->>'bucket','')", filter.Bucket)
	addILike("COALESCE(t.config->>'prefix','')", filter.Prefix)
	addILike("COALESCE(t.config->>'path','')", filter.Path)
	if filter.FilterStatus >= 0 {
		where += fmt.Sprintf(" AND t.status = $%d", argIdx)
		args = append(args, filter.FilterStatus)
		argIdx++
	}
	return where, args, argIdx
}

func mergeDataIntegrationCleanTaskIds(id int64, ids []int64) []int64 {
	result := make([]int64, 0, len(ids)+1)
	seen := make(map[int64]struct{}, len(ids)+1)
	if id > 0 {
		result = append(result, id)
		seen[id] = struct{}{}
	}
	for _, item := range ids {
		if item <= 0 {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		result = append(result, item)
		seen[item] = struct{}{}
	}
	return result
}

func (s *sRule) resolveCleanTaskOperationIds(ctx context.Context, filter dataIntegrationCleanTaskOperationFilter) ([]int64, error) {
	if !filter.All {
		ids := mergeDataIntegrationCleanTaskIds(0, filter.Ids)
		if len(ids) == 0 {
			return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "请选择要操作的数据清洗")
		}
		for _, id := range ids {
			if err := checkCreatorDataScopeAccess(ctx, "sys_data_integration_clean_task", "t", id); err != nil {
				return nil, err
			}
		}
		return ids, nil
	}

	tenantId := tenantIdFromContext(ctx)
	where := "t.tenant_id = $1 AND t.deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2
	where, args, argIdx = appendDataIntegrationCleanTaskFilters(where, args, argIdx, filter)
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	creatorJoin := buildCreatorDataScopeJoin("t", "creator")
	dataScopeCondition, dataScopeArgs, nextIdx := buildCreatorDataScopeCondition("creator", dataScope, argIdx)
	where += dataScopeCondition
	args = append(args, dataScopeArgs...)
	argIdx = nextIdx

	query := fmt.Sprintf(`
		SELECT t.id
		  FROM sys_data_integration_clean_task t
		  `+creatorJoin+`
		  LEFT JOIN sys_data_integration_source s ON s.id=t.source_id AND s.tenant_id=t.tenant_id AND s.deleted_at IS NULL
		 WHERE %s
		 ORDER BY t.id ASC`, where)
	var rows []struct {
		Id int64 `json:"id"`
	}
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&rows); err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.Id)
	}
	return ids, nil
}

func (s *sRule) CleanTaskDelete(ctx context.Context, req *v1.DataIntegrationCleanTaskDeleteReq) error {
	ids, err := s.resolveCleanTaskOperationIds(ctx, dataIntegrationCleanTaskOperationFilter{
		Ids:          req.Ids,
		All:          req.All,
		Keyword:      req.Keyword,
		SourceId:     req.SourceId,
		SourceType:   req.SourceType,
		Topic:        req.Topic,
		GroupId:      req.GroupId,
		Broker:       req.Broker,
		Username:     req.Username,
		Bucket:       req.Bucket,
		Prefix:       req.Prefix,
		Path:         req.Path,
		FilterStatus: req.FilterStatus,
	})
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	tenantId := tenantIdFromContext(ctx)
	now := time.Now()
	for _, id := range ids {
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE sys_data_integration_clean_task SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userIdFromContext(ctx), now, id, tenantId,
		); err != nil {
			return err
		}
	}
	DataIntegrationRunner().RefreshNow(ctx)
	return nil
}

func (s *sRule) SetCleanTaskStatus(ctx context.Context, req *v1.DataIntegrationCleanTaskStatusReq) error {
	ids, err := s.resolveCleanTaskOperationIds(ctx, dataIntegrationCleanTaskOperationFilter{
		Ids:          mergeDataIntegrationCleanTaskIds(req.Id, req.Ids),
		All:          req.All,
		Keyword:      req.Keyword,
		SourceId:     req.SourceId,
		SourceType:   req.SourceType,
		Topic:        req.Topic,
		GroupId:      req.GroupId,
		Broker:       req.Broker,
		Username:     req.Username,
		Bucket:       req.Bucket,
		Prefix:       req.Prefix,
		Path:         req.Path,
		FilterStatus: req.FilterStatus,
	})
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	tenantId := tenantIdFromContext(ctx)
	for _, id := range ids {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE sys_data_integration_clean_task SET status=$1, updated_by=$2, updated_at=NOW() WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			req.Status, userIdFromContext(ctx), id, tenantId,
		)
		if err != nil {
			return err
		}
	}
	DataIntegrationRunner().RefreshNow(ctx)
	return nil
}

func (s *sRule) CleanTaskTest(ctx context.Context, req *v1.DataIntegrationCleanTaskTestReq) (*v1.DataIntegrationCleanTaskTestRes, error) {
	if err := checkCreatorDataScopeAccess(ctx, "sys_data_integration_source", "ds", req.SourceId); err != nil {
		return nil, err
	}
	source, err := s.loadDataIntegrationSourceMeta(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	if err := validateDataIntegrationCleanTaskConfig(source.EndpointType, req.Config); err != nil {
		return &v1.DataIntegrationCleanTaskTestRes{Success: false, Message: err.Error()}, nil
	}
	return &v1.DataIntegrationCleanTaskTestRes{Success: true, Message: "数据清洗输入配置有效"}, nil
}

func (s *sRule) OutputSourceList(ctx context.Context, req *v1.DataIntegrationOutputSourceListReq) (*v1.DataIntegrationOutputSourceListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "sink.tenant_id = $1 AND sink.deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.Keyword != "" {
		where += fmt.Sprintf(" AND (sink.name ILIKE $%d OR sink.code ILIKE $%d)", argIdx, argIdx)
		args = append(args, "%"+strings.TrimSpace(req.Keyword)+"%")
		argIdx++
	}
	if req.OutputType != "" {
		where += fmt.Sprintf(" AND sink.sink_type = $%d", argIdx)
		args = append(args, strings.ToLower(strings.TrimSpace(req.OutputType)))
		argIdx++
	}
	if req.Status >= 0 {
		where += fmt.Sprintf(" AND sink.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	creatorJoin := buildCreatorDataScopeJoin("sink", "creator")
	dataScopeCondition, dataScopeArgs, nextIdx := buildCreatorDataScopeCondition("creator", dataScope, argIdx)
	where += dataScopeCondition
	args = append(args, dataScopeArgs...)
	argIdx = nextIdx
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_data_integration_output_source sink"+creatorJoin+" WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT sink.id, sink.tenant_id, sink.name, sink.code, sink.sink_type, sink.config::text AS config, sink.status, sink.remark, sink.created_at
		  FROM sys_data_integration_output_source sink
		  `+creatorJoin+`
		 WHERE %s
		 ORDER BY sink.created_at DESC, sink.id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var rows []struct {
		Id         int64  `json:"id"`
		TenantId   string `json:"tenant_id"`
		Name       string `json:"name"`
		Code       string `json:"code"`
		OutputType string `json:"sink_type"`
		Config     string `json:"config"`
		Status     int    `json:"status"`
		Remark     string `json:"remark"`
		CreatedAt  string `json:"created_at"`
	}
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]v1.DataIntegrationOutputSourceItem, 0, len(rows))
	for _, row := range rows {
		config := maskRuleEndpointConfig(parseRuleConfig(row.Config))
		items = append(items, v1.DataIntegrationOutputSourceItem{
			Id: row.Id, TenantId: row.TenantId, Name: row.Name, Code: row.Code, OutputType: row.OutputType,
			Config: config, Status: row.Status, Remark: row.Remark, CreatedAt: row.CreatedAt,
		})
	}
	return &v1.DataIntegrationOutputSourceListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) OutputSourceEdit(ctx context.Context, req *v1.DataIntegrationOutputSourceEditReq) (*v1.DataIntegrationOutputSourceEditRes, error) {
	outputType := strings.ToLower(strings.TrimSpace(req.OutputType))
	if !isAllowedDataIntegrationOutputSourceType(outputType) {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "数据输出类型无效")
	}
	config := req.Config
	id := req.Id
	if id > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "sys_data_integration_output_source", "sink", id); err != nil {
			return nil, err
		}
		current, err := s.loadRuleEndpointConfig(ctx, "sys_data_integration_output_source", id, tenantIdFromContext(ctx))
		if err != nil {
			return nil, normalizeRuleEndpointConfigLoadError(err, "数据输出")
		}
		config = mergeMaskedRuleEndpointConfig(current, config)
	}
	encryptedConfig, err := encryptRuleEndpointConfig(config, ruleConfigAesKey(ctx))
	if err != nil {
		return nil, err
	}
	configJSON := encodeRuleConfig(encryptedConfig)
	if id > 0 {
		_, err := g.DB().Ctx(ctx).Exec(ctx, `
			UPDATE sys_data_integration_output_source
			   SET name=$1, code=$2, sink_type=$3, config=CAST($4 AS jsonb), status=$5, remark=$6,
			       updated_by=$7, updated_at=NOW()
			 WHERE id=$8 AND tenant_id=$9 AND deleted_at IS NULL`,
			req.Name, req.Code, outputType, configJSON, req.Status, req.Remark, userIdFromContext(ctx), id, tenantIdFromContext(ctx),
		)
		return &v1.DataIntegrationOutputSourceEditRes{Id: id}, err
	}
	id = utility.GenID()
	_, err = g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO sys_data_integration_output_source
		    (id, tenant_id, name, code, sink_type, config, status, remark, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,CAST($6 AS jsonb),$7,$8,$9,NOW())`,
		id, tenantIdFromContext(ctx), req.Name, req.Code, outputType, configJSON, req.Status, req.Remark, userIdFromContext(ctx),
	)
	return &v1.DataIntegrationOutputSourceEditRes{Id: id}, err
}

func (s *sRule) OutputSourceDelete(ctx context.Context, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	now := time.Now()
	for _, id := range ids {
		if err := checkCreatorDataScopeAccess(ctx, "sys_data_integration_output_source", "sink", id); err != nil {
			return err
		}
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE sys_data_integration_output_source SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userIdFromContext(ctx), now, id, tenantId,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *sRule) SetOutputSourceStatus(ctx context.Context, id int64, status int) error {
	if err := checkCreatorDataScopeAccess(ctx, "sys_data_integration_output_source", "sink", id); err != nil {
		return err
	}
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE sys_data_integration_output_source SET status=$1, updated_by=$2, updated_at=NOW() WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
		status, userIdFromContext(ctx), id, tenantIdFromContext(ctx),
	)
	return err
}

func (s *sRule) OutputSourceTest(ctx context.Context, req *v1.DataIntegrationOutputSourceTestReq) (*v1.DataIntegrationOutputSourceTestRes, error) {
	outputType := strings.ToLower(strings.TrimSpace(req.OutputType))
	if !isAllowedDataIntegrationOutputSourceType(outputType) {
		return &v1.DataIntegrationOutputSourceTestRes{Success: false, Message: "数据输出类型无效"}, nil
	}
	if err := validateDataIntegrationOutputSourceConfig(outputType, req.Config); err != nil {
		return &v1.DataIntegrationOutputSourceTestRes{Success: false, Message: err.Error()}, nil
	}
	message := strings.TrimSpace(req.Message)
	if message == "" {
		message = "Vogo 规则引擎测试告警"
	}
	if err := sendOutputPayload(ctx, outputType, req.Config, map[string]any{"message": message}); err != nil {
		return &v1.DataIntegrationOutputSourceTestRes{Success: false, Message: err.Error()}, nil
	}
	return &v1.DataIntegrationOutputSourceTestRes{Success: true, Message: "数据输出测试成功"}, nil
}

func (s *sRule) OutputRouteList(ctx context.Context, req *v1.RuleOutputRouteListReq) (*v1.RuleOutputRouteListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "r.tenant_id = $1 AND r.deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.Keyword != "" {
		where += fmt.Sprintf(" AND (r.name ILIKE $%d OR r.code ILIKE $%d)", argIdx, argIdx+1)
		keyword := "%" + strings.TrimSpace(req.Keyword) + "%"
		args = append(args, keyword, keyword)
		argIdx += 2
	}
	if req.SinkType != "" {
		where += fmt.Sprintf(" AND s.sink_type = $%d", argIdx)
		args = append(args, strings.ToLower(strings.TrimSpace(req.SinkType)))
		argIdx++
	}
	if req.Status >= 0 {
		where += fmt.Sprintf(" AND r.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	creatorJoin := buildCreatorDataScopeJoin("r", "creator")
	dataScopeCondition, dataScopeArgs, nextIdx := buildCreatorDataScopeCondition("creator", dataScope, argIdx)
	where += dataScopeCondition
	args = append(args, dataScopeArgs...)
	argIdx = nextIdx
	totalVal, err := g.DB().Ctx(ctx).Raw(`
		SELECT COUNT(*)
		  FROM sys_rule_output_route r
		  `+creatorJoin+`
		  LEFT JOIN sys_data_integration_output_source s ON s.id=r.sink_id AND s.tenant_id=r.tenant_id AND s.deleted_at IS NULL
		 WHERE `+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT r.id, r.tenant_id, r.sink_id, COALESCE(s.code,'') AS sink_code, COALESCE(s.sink_type,'') AS sink_type,
		       r.name, r.code, r.event_type, r.config::text AS config, r.status, r.remark, r.created_at
		  FROM sys_rule_output_route r
		  `+creatorJoin+`
		  LEFT JOIN sys_data_integration_output_source s ON s.id=r.sink_id AND s.tenant_id=r.tenant_id AND s.deleted_at IS NULL
		 WHERE %s
		 ORDER BY r.created_at DESC, r.id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var rows []struct {
		Id        int64  `json:"id"`
		TenantId  string `json:"tenant_id"`
		SinkId    int64  `json:"sink_id"`
		SinkCode  string `json:"sink_code"`
		SinkType  string `json:"sink_type"`
		Name      string `json:"name"`
		Code      string `json:"code"`
		EventType string `json:"event_type"`
		Config    string `json:"config"`
		Status    int    `json:"status"`
		Remark    string `json:"remark"`
		CreatedAt string `json:"created_at"`
	}
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]v1.RuleOutputRouteItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, v1.RuleOutputRouteItem{
			Id: row.Id, TenantId: row.TenantId, SinkId: row.SinkId, SinkCode: row.SinkCode, SinkType: row.SinkType,
			Name: row.Name, Code: row.Code, EventType: row.EventType, Config: maskRuleEndpointConfig(parseRuleConfig(row.Config)),
			Status: row.Status, Remark: row.Remark, CreatedAt: row.CreatedAt,
		})
	}
	return &v1.RuleOutputRouteListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) OutputRouteEdit(ctx context.Context, req *v1.RuleOutputRouteEditReq) (*v1.RuleOutputRouteEditRes, error) {
	if err := checkCreatorDataScopeAccess(ctx, "sys_data_integration_output_source", "sink", req.SinkId); err != nil {
		return nil, err
	}
	sink, err := s.loadDataIntegrationOutputSourceMeta(ctx, req.SinkId)
	if err != nil {
		return nil, err
	}
	if err := validateRuleOutputRouteConfig(sink.EndpointType, req.Config); err != nil {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), err.Error())
	}
	config := req.Config
	id := req.Id
	if id > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "sys_rule_output_route", "r", id); err != nil {
			return nil, err
		}
		current, err := s.loadRuleEndpointConfig(ctx, "sys_rule_output_route", id, tenantIdFromContext(ctx))
		if err != nil {
			return nil, normalizeRuleEndpointConfigLoadError(err, "输出任务")
		}
		config = mergeMaskedRuleEndpointConfig(current, config)
	}
	encryptedConfig, err := encryptRuleEndpointConfig(config, ruleConfigAesKey(ctx))
	if err != nil {
		return nil, err
	}
	configJSON := encodeRuleConfig(encryptedConfig)
	if id > 0 {
		_, err := g.DB().Ctx(ctx).Exec(ctx, `
			UPDATE sys_rule_output_route
			   SET sink_id=$1, name=$2, code=$3, event_type=$4, config=CAST($5 AS jsonb), status=$6, remark=$7,
			       updated_by=$8, updated_at=NOW()
			 WHERE id=$9 AND tenant_id=$10 AND deleted_at IS NULL`,
			req.SinkId, req.Name, req.Code, req.EventType, configJSON, req.Status, req.Remark, userIdFromContext(ctx), id, tenantIdFromContext(ctx),
		)
		return &v1.RuleOutputRouteEditRes{Id: id}, err
	}
	id = utility.GenID()
	_, err = g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO sys_rule_output_route
		    (id, tenant_id, sink_id, name, code, event_type, config, status, remark, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,CAST($7 AS jsonb),$8,$9,$10,NOW())`,
		id, tenantIdFromContext(ctx), req.SinkId, req.Name, req.Code, req.EventType, configJSON, req.Status, req.Remark, userIdFromContext(ctx),
	)
	return &v1.RuleOutputRouteEditRes{Id: id}, err
}

func (s *sRule) OutputRouteDelete(ctx context.Context, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	now := time.Now()
	for _, id := range ids {
		if err := checkCreatorDataScopeAccess(ctx, "sys_rule_output_route", "r", id); err != nil {
			return err
		}
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE sys_rule_output_route SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userIdFromContext(ctx), now, id, tenantId,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *sRule) SetOutputRouteStatus(ctx context.Context, id int64, status int) error {
	if err := checkCreatorDataScopeAccess(ctx, "sys_rule_output_route", "r", id); err != nil {
		return err
	}
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE sys_rule_output_route SET status=$1, updated_by=$2, updated_at=NOW() WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
		status, userIdFromContext(ctx), id, tenantIdFromContext(ctx),
	)
	return err
}

func (s *sRule) Ingest(ctx context.Context, req *v1.RuleIngestReq) (*v1.RuleIngestRes, error) {
	tenantId := normalizeTenantId(req.TenantId)
	var result *RuleDecisionResult
	var eventId int64
	var decideErr error
	err := Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context) error {
		var source struct {
			Id         int64  `json:"id"`
			Code       string `json:"code"`
			SourceType string `json:"source_type"`
			Config     string `json:"config"`
		}
		if err := g.DB().Ctx(ctx).Raw(`
			SELECT id, code, source_type, config::text AS config
			  FROM sys_data_integration_source
			 WHERE tenant_id=$1 AND code=$2 AND status=1 AND deleted_at IS NULL
			 LIMIT 1`, tenantId, strings.TrimSpace(req.SourceCode)).Scan(&source); err != nil {
			return err
		}
		if source.Id == 0 {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "数据输入不存在或已停用")
		}
		if source.SourceType != "http" {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "该数据输入不支持 HTTP 直接接入")
		}
		config, err := decryptRuleEndpointConfig(parseRuleConfig(source.Config), ruleConfigAesKey(ctx))
		if err != nil {
			return err
		}
		if !verifyDataSourceToken(ctx, req.Token, config) {
			return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "数据输入令牌无效")
		}
		eventType := strings.TrimSpace(req.EventType)
		if eventType == "" {
			eventType = ruleEventTypeFromPayload(req.Payload, "")
		}
		payload := copyRulePayload(req.Payload)
		eventId = utility.GenID()
		payload["eventId"] = eventId
		payload["sourceCode"] = source.Code
		payload["sourceType"] = source.SourceType
		status := "success"
		errorText := ""
		decision, err := s.Decide(ctx, RuleInput{TenantId: tenantId, EventType: eventType, Context: payload})
		decideErr = err
		if decideErr != nil {
			status = "failed"
			errorText = decideErr.Error()
		} else {
			result = decision
		}
		payloadJSON := encodeRuleConfig(payload)
		ruleIdsJSON := "[]"
		if result != nil {
			ruleIdsBytes, _ := json.Marshal(result.MatchedRuleIds)
			ruleIdsJSON = string(ruleIdsBytes)
		}
		decisionText := ""
		if result != nil {
			decisionText = string(result.Decision)
		}
		if _, err := g.DB().Ctx(ctx).Exec(ctx, `
			INSERT INTO sys_data_integration_clean_log
			    (id, tenant_id, source_id, source_code, event_type, payload, decision, matched_rule_ids, status, error, created_at)
			VALUES ($1,$2,$3,$4,$5,CAST($6 AS jsonb),$7,CAST($8 AS jsonb),$9,$10,NOW())`,
			eventId, tenantId, source.Id, source.Code, eventType, payloadJSON, decisionText, ruleIdsJSON, status, errorText,
		); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if decideErr != nil {
		return nil, decideErr
	}
	if result == nil {
		result = &RuleDecisionResult{Decision: RuleDecisionAllow}
	}
	return &v1.RuleIngestRes{
		Decision: string(result.Decision),
		Reason:   result.Reason,
		EventId:  eventId,
		RuleIds:  stringifyInt64Slice(result.MatchedRuleIds),
	}, nil
}

func (s *sRule) List(ctx context.Context, req *v1.RuleListReq) (*v1.RuleListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "r.deleted_at IS NULL AND ((r.scope='platform' AND r.tenant_id='default') OR r.tenant_id=$1)"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.Keyword != "" {
		where += fmt.Sprintf(" AND (r.name ILIKE $%d OR r.code ILIKE $%d)", argIdx, argIdx)
		args = append(args, "%"+strings.TrimSpace(req.Keyword)+"%")
		argIdx++
	}
	if req.EventType != "" {
		where += fmt.Sprintf(" AND r.event_type = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.EventType))
		argIdx++
	}
	if req.SetId > 0 {
		where += fmt.Sprintf(" AND r.set_id = $%d", argIdx)
		args = append(args, req.SetId)
		argIdx++
	}
	if req.Status >= 0 {
		where += fmt.Sprintf(" AND r.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	creatorJoin := buildCreatorDataScopeJoin("r", "creator")
	dataScopeCondition, dataScopeArgs, nextIdx := buildPlatformAwareCreatorDataScopeCondition("r", "creator", dataScope, argIdx)
	where += dataScopeCondition
	args = append(args, dataScopeArgs...)
	argIdx = nextIdx
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_rule r"+creatorJoin+" WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT r.id, r.tenant_id, r.set_id, r.scope, r.name, r.code, r.event_type, r.decision_type, r.decision,
		       r.condition_expression, COALESCE(r.condition_json::text, '{}') AS condition_json,
		       r.priority, r.stop_on_match, r.status, r.remark, r.created_at
		  FROM sys_rule r
		  `+creatorJoin+`
		 WHERE %s
		 ORDER BY r.priority DESC, r.created_at DESC, r.id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var rows []struct {
		Id                  int64  `json:"id"`
		TenantId            string `json:"tenant_id"`
		SetId               int64  `json:"set_id"`
		Scope               string `json:"scope"`
		Name                string `json:"name"`
		Code                string `json:"code"`
		EventType           string `json:"event_type"`
		DecisionType        string `json:"decision_type"`
		Decision            string `json:"decision"`
		ConditionExpression string `json:"condition_expression"`
		ConditionJson       string `json:"condition_json"`
		Priority            int    `json:"priority"`
		StopOnMatch         bool   `json:"stop_on_match"`
		Status              int    `json:"status"`
		Remark              string `json:"remark"`
		CreatedAt           string `json:"created_at"`
	}
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]v1.RuleItem, 0, len(rows))
	for _, row := range rows {
		conditionJson := map[string]any{}
		_ = json.Unmarshal([]byte(row.ConditionJson), &conditionJson)
		items = append(items, v1.RuleItem{
			Id: row.Id, TenantId: row.TenantId, SetId: row.SetId, Scope: row.Scope, Name: row.Name, Code: row.Code,
			EventType: row.EventType, DecisionType: row.DecisionType, Decision: row.Decision,
			ConditionExpression: row.ConditionExpression, ConditionJson: conditionJson, Priority: row.Priority,
			StopOnMatch: row.StopOnMatch, Status: row.Status, Remark: row.Remark, CreatedAt: row.CreatedAt,
		})
	}
	for i := range items {
		actions, err := s.loadActions(ctx, items[i].TenantId, items[i].Id)
		if err != nil {
			return nil, err
		}
		items[i].Actions = actions
	}
	return &v1.RuleListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) Edit(ctx context.Context, req *v1.RuleEditReq) (*v1.RuleEditRes, error) {
	if err := s.validateRuleEdit(ctx, req); err != nil {
		return nil, err
	}
	currentTenantId := tenantIdFromContext(ctx)
	tenantId := currentTenantId
	if req.Scope == "platform" {
		if currentTenantId != "default" {
			return nil, gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "只有平台租户可以维护平台规则")
		}
		tenantId = "default"
	}
	userId := userIdFromContext(ctx)
	now := time.Now()
	ruleId := req.Id
	if req.SetId > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "sys_rule_set", "rs", req.SetId); err != nil {
			return nil, err
		}
	}
	conditionJSON, _ := json.Marshal(req.ConditionJson)
	if len(conditionJSON) == 0 || string(conditionJSON) == "null" {
		conditionJSON = []byte("{}")
	}
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if ruleId > 0 {
			if err := checkCreatorDataScopeAccess(ctx, "sys_rule", "r", ruleId); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `
				UPDATE sys_rule
				   SET set_id=$1, scope=$2, name=$3, code=$4, event_type=$5, decision_type=$6, decision=$7,
				       condition_expression=$8, condition_json=CAST($9 AS jsonb), priority=$10, stop_on_match=$11, status=$12,
				       remark=$13, updated_by=$14, updated_at=$15
				 WHERE id=$16 AND tenant_id=$17 AND deleted_at IS NULL`,
				req.SetId, req.Scope, req.Name, req.Code, req.EventType, req.DecisionType, req.Decision,
				req.ConditionExpression, string(conditionJSON), req.Priority, req.StopOnMatch, req.Status,
				req.Remark, userId, now, ruleId, tenantId,
			)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM sys_rule_action WHERE rule_id=$1 AND tenant_id=$2`, ruleId, tenantId); err != nil {
				return err
			}
		} else {
			ruleId = utility.GenID()
			_, err := tx.ExecContext(ctx, `
				INSERT INTO sys_rule
				    (id, tenant_id, set_id, scope, name, code, event_type, decision_type, decision,
				     condition_expression, condition_json, priority, stop_on_match, status, remark, created_by, created_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,CAST($11 AS jsonb),$12,$13,$14,$15,$16,$17)`,
				ruleId, tenantId, req.SetId, req.Scope, req.Name, req.Code, req.EventType, req.DecisionType, req.Decision,
				req.ConditionExpression, string(conditionJSON), req.Priority, req.StopOnMatch, req.Status, req.Remark, userId, now,
			)
			if err != nil {
				return err
			}
		}
		for _, action := range req.Actions {
			params, _ := json.Marshal(action.ActionParams)
			_, err := tx.ExecContext(ctx, `
				INSERT INTO sys_rule_action
				    (id, tenant_id, rule_id, action_type, action_params, sort, status, created_by, created_at)
				VALUES ($1,$2,$3,$4,CAST($5 AS jsonb),$6,$7,$8,$9)`,
				utility.GenID(), tenantId, ruleId, action.ActionType, string(params), action.Sort, action.Status, userId, now,
			)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &v1.RuleEditRes{Id: ruleId}, nil
}

func (s *sRule) validateRuleEdit(ctx context.Context, req *v1.RuleEditReq) error {
	if req.Scope == "" {
		req.Scope = "tenant"
	}
	if req.Scope != "tenant" && req.Scope != "platform" {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "规则作用域无效")
	}
	if req.DecisionType == "" {
		req.DecisionType = "event"
	}
	if req.Decision == "" {
		req.Decision = string(RuleDecisionAllow)
	}
	switch RuleDecision(req.Decision) {
	case RuleDecisionAllow, RuleDecisionDeny, RuleDecisionReview, RuleDecisionChallenge:
	default:
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "规则决策无效")
	}
	if _, err := evaluateRuleExpressionWithFields(req.ConditionExpression, map[string]any{}, s.eventFields(ctx, req.EventType)); err != nil {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "CEL 表达式无效: "+err.Error())
	}
	tenantId := tenantIdForRuleScope(ctx, req.Scope)
	for _, action := range req.Actions {
		definition, ok, err := s.loadActionDefinition(ctx, tenantId, action.ActionType)
		if err != nil {
			return err
		}
		if !ok {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "动作定义不存在或已停用: "+action.ActionType)
		}
		if definition.ExecutorType == "webhook.call" {
			url := fmt.Sprint(action.ActionParams["url"])
			if !strings.HasPrefix(strings.ToLower(url), "https://") {
				return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "Webhook 只允许 HTTPS")
			}
		}
	}
	return nil
}

func (s *sRule) Delete(ctx context.Context, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	now := time.Now()
	for _, id := range ids {
		if err := checkCreatorDataScopeAccess(ctx, "sys_rule", "r", id); err != nil {
			return err
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE sys_rule SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userIdFromContext(ctx), now, id, tenantId,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *sRule) SetStatus(ctx context.Context, id int64, status int) error {
	if err := checkCreatorDataScopeAccess(ctx, "sys_rule", "r", id); err != nil {
		return err
	}
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE sys_rule SET status=$1, updated_by=$2, updated_at=$3 WHERE id=$4 AND tenant_id=$5 AND deleted_at IS NULL`,
		status, userIdFromContext(ctx), time.Now(), id, tenantIdFromContext(ctx),
	)
	return err
}

func (s *sRule) Test(ctx context.Context, req *v1.RuleTestReq) (*v1.RuleTestRes, error) {
	tenantId := tenantIdFromContext(ctx)
	for _, action := range req.Actions {
		if _, ok, err := s.loadActionDefinition(ctx, tenantId, action.ActionType); err != nil {
			return nil, err
		} else if !ok {
			return &v1.RuleTestRes{Matched: false, Error: "动作定义不存在或已停用: " + action.ActionType}, nil
		}
	}
	matched, err := evaluateRuleExpressionWithFields(req.ConditionExpression, req.Context, s.eventFields(ctx, req.EventType))
	if err != nil {
		return &v1.RuleTestRes{Matched: false, Error: err.Error()}, nil
	}
	return &v1.RuleTestRes{Matched: matched}, nil
}

func (s *sRule) FieldTemplates(ctx context.Context, req *v1.DataIntegrationFieldTemplateListReq) (v1.DataIntegrationFieldTemplateListRes, error) {
	if req == nil {
		req = &v1.DataIntegrationFieldTemplateListReq{Status: -1}
	}
	tenantId := tenantIdFromContext(ctx)
	where := "deleted_at IS NULL AND ((scope='platform' AND tenant_id='default') OR tenant_id=$1)"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.EventType != "" {
		where += fmt.Sprintf(" AND event_type = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.EventType))
		argIdx++
	}
	if req.Keyword != "" {
		where += fmt.Sprintf(" AND (title ILIKE $%d OR event_type ILIKE $%d)", argIdx, argIdx)
		args = append(args, "%"+strings.TrimSpace(req.Keyword)+"%")
		argIdx++
	}
	if req.Status >= 0 {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, req.Status)
	}
	var rows []struct {
		Id        int64  `json:"id"`
		TenantId  string `json:"tenant_id"`
		Scope     string `json:"scope"`
		EventType string `json:"event_type"`
		Title     string `json:"title"`
		Fields    string `json:"fields"`
		Examples  string `json:"examples"`
		Status    int    `json:"status"`
		Remark    string `json:"remark"`
		CreatedAt string `json:"created_at"`
	}
	if err := g.DB().Ctx(ctx).Raw(fmt.Sprintf(`
		SELECT id, tenant_id, scope, event_type, title, fields::text AS fields, examples::text AS examples, status, remark, created_at
		  FROM sys_data_integration_field_template
		 WHERE %s
		 ORDER BY scope ASC, event_type ASC, id ASC`, where), args...).Scan(&rows); err != nil {
		return filterDefaultDataIntegrationFieldTemplates(req), nil
	}
	items := make(v1.DataIntegrationFieldTemplateListRes, 0, len(rows))
	for _, row := range rows {
		items = append(items, v1.DataIntegrationFieldTemplateItem{
			Id: row.Id, TenantId: row.TenantId, Scope: row.Scope, EventType: row.EventType, Title: row.Title,
			Fields: parseRuleFields(row.Fields), Examples: parseRuleExamples(row.Examples), Status: row.Status, Remark: row.Remark, CreatedAt: row.CreatedAt,
		})
	}
	return items, nil
}

func (s *sRule) FieldTemplateEdit(ctx context.Context, req *v1.DataIntegrationFieldTemplateEditReq) (*v1.DataIntegrationFieldTemplateEditRes, error) {
	if req.Scope == "" {
		req.Scope = "tenant"
	}
	if err := validateRuleScopeForCurrentTenant(ctx, req.Scope); err != nil {
		return nil, err
	}
	tenantId := tenantIdForRuleScope(ctx, req.Scope)
	fieldsJSON := encodeRuleAny(req.Fields)
	examplesJSON := encodeRuleAny(req.Examples)
	id := req.Id
	if id > 0 {
		_, err := g.DB().Ctx(ctx).Exec(ctx, `
			UPDATE sys_data_integration_field_template
			   SET scope=$1, event_type=$2, title=$3, fields=CAST($4 AS jsonb), examples=CAST($5 AS jsonb), status=$6,
			       remark=$7, updated_by=$8, updated_at=NOW()
			 WHERE id=$9 AND tenant_id=$10 AND deleted_at IS NULL`,
			req.Scope, req.EventType, req.Title, fieldsJSON, examplesJSON, req.Status, req.Remark, userIdFromContext(ctx), id, tenantId,
		)
		return &v1.DataIntegrationFieldTemplateEditRes{Id: id}, err
	}
	id = utility.GenID()
	_, err := g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO sys_data_integration_field_template
		    (id, tenant_id, scope, event_type, title, fields, examples, status, remark, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,CAST($6 AS jsonb),CAST($7 AS jsonb),$8,$9,$10,NOW())`,
		id, tenantId, req.Scope, req.EventType, req.Title, fieldsJSON, examplesJSON, req.Status, req.Remark, userIdFromContext(ctx),
	)
	return &v1.DataIntegrationFieldTemplateEditRes{Id: id}, err
}

func (s *sRule) FieldTemplateDelete(ctx context.Context, ids []int64) error {
	return softDeleteRuleMetadata(ctx, "sys_data_integration_field_template", ids)
}

func (s *sRule) SetFieldTemplateStatus(ctx context.Context, id int64, status int) error {
	return setRuleMetadataStatus(ctx, "sys_data_integration_field_template", id, status)
}

func (s *sRule) ActionDefinitions(ctx context.Context, req *v1.RuleActionListReq) (v1.RuleActionListRes, error) {
	if req == nil {
		req = &v1.RuleActionListReq{Status: -1}
	}
	tenantId := tenantIdFromContext(ctx)
	where := "deleted_at IS NULL AND ((scope='platform' AND tenant_id='default') OR tenant_id=$1)"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.Keyword != "" {
		where += fmt.Sprintf(" AND (title ILIKE $%d OR action_type ILIKE $%d)", argIdx, argIdx)
		args = append(args, "%"+strings.TrimSpace(req.Keyword)+"%")
		argIdx++
	}
	if req.Group != "" {
		where += fmt.Sprintf(" AND action_group = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.Group))
		argIdx++
	}
	if req.Status >= 0 {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, req.Status)
	}
	items, err := s.loadActionDefinitions(ctx, where, args...)
	if err != nil {
		result := make(v1.RuleActionListRes, len(ruleActionDefinitions))
		copy(result, ruleActionDefinitions)
		return result, nil
	}
	return items, nil
}

func (s *sRule) ActionDefinitionEdit(ctx context.Context, req *v1.RuleActionEditReq) (*v1.RuleActionEditRes, error) {
	if req.Scope == "" {
		req.Scope = "tenant"
	}
	if err := validateRuleScopeForCurrentTenant(ctx, req.Scope); err != nil {
		return nil, err
	}
	if !ruleActionExecutorAllowed(v1.RuleActionDefinition{ExecutorType: req.ExecutorType}) {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "执行器类型不允许")
	}
	tenantId := tenantIdForRuleScope(ctx, req.Scope)
	paramJSON := encodeRuleAny(req.ParamSchema)
	configJSON := encodeRuleAny(req.ConfigSchema)
	id := req.Id
	if id > 0 {
		_, err := g.DB().Ctx(ctx).Exec(ctx, `
			UPDATE sys_rule_action_definition
			   SET scope=$1, action_type=$2, executor_type=$3, action_group=$4, title=$5, description=$6,
			       async_only=$7, param_schema=CAST($8 AS jsonb), config_schema=CAST($9 AS jsonb), status=$10, remark=$11,
			       updated_by=$12, updated_at=NOW()
			 WHERE id=$13 AND tenant_id=$14 AND deleted_at IS NULL`,
			req.Scope, req.ActionType, req.ExecutorType, req.Group, req.Title, req.Description, req.AsyncOnly,
			paramJSON, configJSON, req.Status, req.Remark, userIdFromContext(ctx), id, tenantId,
		)
		return &v1.RuleActionEditRes{Id: id}, err
	}
	id = utility.GenID()
	_, err := g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO sys_rule_action_definition
		    (id, tenant_id, scope, action_type, executor_type, action_group, title, description, async_only,
		     param_schema, config_schema, status, remark, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,CAST($10 AS jsonb),CAST($11 AS jsonb),$12,$13,$14,NOW())`,
		id, tenantId, req.Scope, req.ActionType, req.ExecutorType, req.Group, req.Title, req.Description, req.AsyncOnly,
		paramJSON, configJSON, req.Status, req.Remark, userIdFromContext(ctx),
	)
	return &v1.RuleActionEditRes{Id: id}, err
}

func (s *sRule) ActionDefinitionDelete(ctx context.Context, ids []int64) error {
	return softDeleteRuleMetadata(ctx, "sys_rule_action_definition", ids)
}

func (s *sRule) SetActionDefinitionStatus(ctx context.Context, id int64, status int) error {
	return setRuleMetadataStatus(ctx, "sys_rule_action_definition", id, status)
}

func (s *sRule) LogList(ctx context.Context, req *v1.RuleLogListReq) (*v1.RuleLogListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "tenant_id = $1"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.RuleId > 0 {
		where += fmt.Sprintf(" AND rule_id = $%d", argIdx)
		args = append(args, req.RuleId)
		argIdx++
	}
	if req.EventType != "" {
		where += fmt.Sprintf(" AND event_type = $%d", argIdx)
		args = append(args, req.EventType)
		argIdx++
	}
	if req.Matched != "" {
		where += fmt.Sprintf(" AND matched = $%d", argIdx)
		args = append(args, req.Matched == "true" || req.Matched == "1")
		argIdx++
	}
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_rule_execution_log WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT id, COALESCE(rule_id, 0) AS rule_id, event_type, decision, matched,
		       COALESCE(input::text, '') AS input, COALESCE(output::text, '') AS output,
		       COALESCE(action_result::text, '[]') AS action_result,
		       error, duration, created_at
		  FROM sys_rule_execution_log
		 WHERE %s
		 ORDER BY created_at DESC, id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var items []v1.RuleLogItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.RuleLogItem{}
	}
	return &v1.RuleLogListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) IngestLogList(ctx context.Context, req *v1.RuleIngestLogListReq) (*v1.RuleIngestLogListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "tenant_id = $1"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.SourceCode != "" {
		where += fmt.Sprintf(" AND source_code = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.SourceCode))
		argIdx++
	}
	if req.EventType != "" {
		where += fmt.Sprintf(" AND event_type = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.EventType))
		argIdx++
	}
	if req.Status != "" {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.Status))
		argIdx++
	}
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_data_integration_clean_log WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT id, source_id, source_code, event_type, payload::text AS payload, decision,
		       matched_rule_ids::text AS matched_rule_ids, status, error, created_at
		  FROM sys_data_integration_clean_log
		 WHERE %s
		 ORDER BY created_at DESC, id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var items []v1.RuleIngestLogItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.RuleIngestLogItem{}
	}
	return &v1.RuleIngestLogListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) OutputLogList(ctx context.Context, req *v1.RuleOutputLogListReq) (*v1.RuleOutputLogListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "tenant_id = $1"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.SinkCode != "" {
		where += fmt.Sprintf(" AND sink_code = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.SinkCode))
		argIdx++
	}
	if req.SinkType != "" {
		where += fmt.Sprintf(" AND sink_type = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.SinkType))
		argIdx++
	}
	if req.Status != "" {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.Status))
		argIdx++
	}
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_rule_output_log WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT id, sink_id, sink_code, sink_type, event_type, payload::text AS payload, status, error, created_at
		  FROM sys_rule_output_log
		 WHERE %s
		 ORDER BY created_at DESC, id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var items []v1.RuleOutputLogItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.RuleOutputLogItem{}
	}
	return &v1.RuleOutputLogListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) EventQueueList(ctx context.Context, req *v1.RuleEventQueueListReq) (*v1.RuleEventQueueListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "tenant_id = $1"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.EventType != "" {
		where += fmt.Sprintf(" AND event_type = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.EventType))
		argIdx++
	}
	if req.Status != "" {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.Status))
		argIdx++
	}
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_rule_event_queue WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT id, event_type, payload::text AS payload, status, retry_count, error, scheduled_at, processed_at, created_at
		  FROM sys_rule_event_queue
		 WHERE %s
		 ORDER BY created_at DESC, id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var items []v1.RuleEventQueueItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.RuleEventQueueItem{}
	}
	return &v1.RuleEventQueueListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) EventQueueRetry(ctx context.Context, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	for _, id := range ids {
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE sys_rule_event_queue
			    SET status='pending', retry_count=0, error='', scheduled_at=NOW(), processed_at=NULL, updated_at=NOW()
			  WHERE id=$1 AND tenant_id=$2 AND status='failed'`,
			id, tenantId,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *sRule) RuntimeStats(ctx context.Context, req *v1.RuleRuntimeStatsReq) (*v1.RuleRuntimeStatsRes, error) {
	tenantId := tenantIdFromContext(ctx)
	res := &v1.RuleRuntimeStatsRes{}
	if value, err := g.DB().Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_rule_event_queue WHERE tenant_id=$1 AND status='pending'`, tenantId).Value(); err != nil {
		return nil, err
	} else {
		res.PendingEvents = value.Int()
	}
	if value, err := g.DB().Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_rule_event_queue WHERE tenant_id=$1 AND status='failed'`, tenantId).Value(); err != nil {
		return nil, err
	} else {
		res.FailedEvents = value.Int()
	}
	if value, err := g.DB().Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_data_integration_clean_log WHERE tenant_id=$1 AND created_at >= CURRENT_DATE`, tenantId).Value(); err != nil {
		return nil, err
	} else {
		res.TodayIngest = value.Int()
	}
	if value, err := g.DB().Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_rule_output_log WHERE tenant_id=$1 AND status='failed'`, tenantId).Value(); err != nil {
		return nil, err
	} else {
		res.FailedOutputs = value.Int()
	}
	return res, nil
}

func (s *sRule) Decide(ctx context.Context, input RuleInput) (*RuleDecisionResult, error) {
	if input.TenantId == "" {
		input.TenantId = tenantIdFromContext(ctx)
	}
	start := time.Now()
	if input.Context == nil {
		input.Context = map[string]any{}
	}
	result := &RuleDecisionResult{Decision: RuleDecisionAllow, Context: input.Context}
	rules, err := s.loadRuntimeRules(ctx, input.TenantId, input.EventType)
	if err != nil {
		return nil, err
	}
	vars := input.ToVars()
	fields := s.eventFields(ctx, input.EventType)
	for _, rule := range rules {
		if !ruleAppliesToTenant(rule.Scope, rule.TenantId, input.TenantId) {
			continue
		}
		matched, evalErr := evaluateRuleExpressionWithFields(rule.ConditionExpression, vars, fields)
		if evalErr != nil {
			if logErr := s.recordExecutionLog(ctx, input.TenantId, rule.Id, input.EventType, string(result.Decision), matched, vars, result, nil, evalErr, time.Since(start)); logErr != nil {
				g.Log().Warningf(ctx, "写入规则执行日志失败: %v", logErr)
			}
			return nil, evalErr
		}
		if !matched {
			if logErr := s.recordExecutionLog(ctx, input.TenantId, rule.Id, input.EventType, string(result.Decision), false, vars, result, nil, nil, time.Since(start)); logErr != nil {
				g.Log().Warningf(ctx, "写入规则执行日志失败: %v", logErr)
			}
			continue
		}
		result.Decision = RuleDecision(rule.Decision)
		result.Reason = rule.Name
		result.MatchedRuleIds = append(result.MatchedRuleIds, rule.Id)
		actions, actionErr := s.loadActions(ctx, rule.TenantId, rule.Id)
		if actionErr != nil {
			if logErr := s.recordExecutionLog(ctx, input.TenantId, rule.Id, input.EventType, string(result.Decision), true, vars, result, nil, actionErr, time.Since(start)); logErr != nil {
				g.Log().Warningf(ctx, "写入规则执行日志失败: %v", logErr)
			}
			return nil, actionErr
		}
		actionResult := s.executeRuleActions(ctx, input.TenantId, actions, vars)
		result.Context["actions"] = actionResult
		if logErr := s.recordExecutionLog(ctx, input.TenantId, rule.Id, input.EventType, string(result.Decision), true, vars, result, actionResult, nil, time.Since(start)); logErr != nil {
			g.Log().Warningf(ctx, "写入规则执行日志失败: %v", logErr)
		}
		if result.Decision != RuleDecisionAllow || rule.StopOnMatch {
			break
		}
	}
	return result, nil
}

func (input RuleInput) ToVars() map[string]any {
	vars := map[string]any{}
	for k, v := range input.Context {
		vars[k] = v
	}
	vars["tenantId"] = input.TenantId
	vars["eventType"] = input.EventType
	vars["path"] = input.Path
	vars["method"] = input.Method
	vars["ip"] = input.IP
	vars["sourceIp"] = input.IP
	vars["userAgent"] = input.UserAgent
	vars["username"] = input.Username
	vars["userId"] = input.UserId
	vars["riskScore"] = input.RiskScore
	vars["payload"] = input.Context
	vars["data"] = input.Context
	return vars
}

func (s *sRule) PublishEvent(ctx context.Context, event RuleEvent) error {
	if event.TenantId == "" {
		event.TenantId = tenantIdFromContext(ctx)
	}
	payload, _ := json.Marshal(event.Payload)
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO sys_rule_event_queue (id, tenant_id, event_type, payload, status, scheduled_at, created_at)
		 VALUES ($1,$2,$3,CAST($4 AS jsonb),'pending',NOW(),NOW())`,
		utility.GenID(), event.TenantId, event.EventType, string(payload),
	)
	return err
}

func (s *sRule) ProcessEventQueue(ctx context.Context) error {
	scopes, err := Tenant().listTenantScopes(ctx, true)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		if err := Tenant().WithTenantContext(ctx, scope.Id, func(ctx context.Context) error {
			return s.processEventQueueForTenant(ctx)
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *sRule) processEventQueueForTenant(ctx context.Context) error {
	var rows []struct {
		Id         int64  `json:"id"`
		TenantId   string `json:"tenant_id"`
		EventType  string `json:"event_type"`
		Payload    string `json:"payload"`
		RetryCount int    `json:"retry_count"`
	}
	if err := g.DB().Ctx(ctx).Raw(`
		SELECT id, tenant_id, event_type, payload::text AS payload, retry_count
		  FROM sys_rule_event_queue
		 WHERE status='pending' AND scheduled_at <= NOW()
		 ORDER BY scheduled_at ASC, id ASC
		 LIMIT 50`).Scan(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		payload := map[string]any{}
		_ = json.Unmarshal([]byte(row.Payload), &payload)
		_, err := s.Decide(ctx, RuleInput{TenantId: row.TenantId, EventType: row.EventType, Context: payload})
		errText := ""
		if err != nil {
			errText = err.Error()
		}
		status, nextRetry := nextRuleQueueStatus(errText, row.RetryCount, ruleQueueMaxRetries)
		backoffSeconds := nextRetry * nextRetry * 30
		if _, updateErr := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE sys_rule_event_queue
			    SET status=$1, error=$2, retry_count=$3,
			        scheduled_at=CASE WHEN $1='pending' THEN NOW() + ($4 || ' seconds')::interval ELSE scheduled_at END,
			        processed_at=CASE WHEN $1='pending' THEN processed_at ELSE NOW() END,
			        updated_at=NOW()
			  WHERE id=$5 AND tenant_id=$6`,
			status, errText, nextRetry, backoffSeconds, row.Id, row.TenantId,
		); updateErr != nil {
			return updateErr
		}
	}
	return nil
}

func (s *sRule) loadRuntimeRules(ctx context.Context, tenantId, eventType string) ([]ruleRuntimeRow, error) {
	var rows []ruleRuntimeRow
	err := g.DB().Ctx(ctx).Raw(`
		SELECT r.id, r.tenant_id, r.set_id, r.scope, r.name, r.event_type, r.decision_type, r.decision,
		       r.condition_expression, r.priority, r.stop_on_match
		  FROM sys_rule r
		  LEFT JOIN sys_rule_set s ON s.id = r.set_id AND s.tenant_id = r.tenant_id AND s.deleted_at IS NULL
		 WHERE r.deleted_at IS NULL
		   AND r.status=1
		   AND r.event_type=$1
		   AND (r.set_id=0 OR s.status=1)
		   AND ((r.scope='platform' AND r.tenant_id='default') OR (r.scope='tenant' AND r.tenant_id=$2))
		 ORDER BY r.priority DESC, r.id ASC`, eventType, tenantId).Scan(&rows)
	return rows, err
}

func (s *sRule) loadActions(ctx context.Context, tenantId string, ruleId int64) ([]v1.RuleActionItem, error) {
	var rows []struct {
		Id           int64  `json:"id"`
		RuleId       int64  `json:"rule_id"`
		ActionType   string `json:"action_type"`
		ActionParams string `json:"action_params"`
		Sort         int    `json:"sort"`
		Status       int    `json:"status"`
	}
	if err := g.DB().Ctx(ctx).Raw(`
			SELECT id, rule_id, action_type, action_params::text AS action_params, sort, status
			  FROM sys_rule_action
			 WHERE tenant_id=$1 AND rule_id=$2 AND status=1
			 ORDER BY sort ASC, id ASC`, tenantId, ruleId).Scan(&rows); err != nil {
		return nil, err
	}
	result := make([]v1.RuleActionItem, 0, len(rows))
	for _, row := range rows {
		params := map[string]any{}
		_ = json.Unmarshal([]byte(row.ActionParams), &params)
		result = append(result, v1.RuleActionItem{
			Id: row.Id, RuleId: row.RuleId, ActionType: row.ActionType, ActionParams: params, Sort: row.Sort, Status: row.Status,
		})
	}
	return result, nil
}

func (s *sRule) executeRuleActions(ctx context.Context, tenantId string, actions []v1.RuleActionItem, vars map[string]any) []map[string]any {
	result := make([]map[string]any, 0, len(actions))
	for _, action := range actions {
		item := map[string]any{"actionType": action.ActionType, "ok": true}
		if err := s.executeRuleAction(ctx, tenantId, action, vars); err != nil {
			item["ok"] = false
			item["error"] = err.Error()
			result = append(result, item)
			continue
		}
		result = append(result, item)
	}
	return result
}

func (s *sRule) executeRuleAction(ctx context.Context, tenantId string, action v1.RuleActionItem, vars map[string]any) error {
	definition, ok, err := s.loadActionDefinition(ctx, tenantId, action.ActionType)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("动作定义不存在或已停用: %s", action.ActionType)
	}
	executorType := strings.TrimSpace(definition.ExecutorType)
	if executorType == "" {
		executorType = action.ActionType
	}
	params := mergeActionParams(action.ActionParams, vars)
	switch executorType {
	case "risk.deny":
		return s.writeRuleSystemLog(ctx, tenantId, "规则拒绝操作", fmt.Sprint(params["reason"]), params)
	case "risk.review":
		return s.writeRuleSecurityEvent(ctx, tenantId, "review_required", fmt.Sprint(params["reason"]), params)
	case "risk.challenge":
		return s.writeRuleSecurityEvent(ctx, tenantId, "challenge_required", fmt.Sprint(params["challengeType"]), params)
	case "risk.mark_risk", "security.raise_risk":
		return s.writeRuleSecurityEvent(ctx, tenantId, "risk_marked", fmt.Sprint(params["riskLevel"]), params)
	case "security.alert":
		outputCode := strings.TrimSpace(fmt.Sprint(params["outputCode"]))
		if outputCode == "" {
			outputCode = strings.TrimSpace(fmt.Sprint(params["sinkCode"]))
		}
		if outputCode != "" {
			payload := copyRulePayload(vars)
			payload["message"] = fmt.Sprint(params["message"])
			payload["eventType"] = fmt.Sprint(params["eventType"])
			return s.sendDataIntegrationOutputSource(ctx, tenantId, outputCode, payload)
		}
		return s.writeRuleSystemLog(ctx, tenantId, "规则安全告警", fmt.Sprint(params["message"]), params)
	case "security.kick_session":
		userId := toInt64(params["userId"])
		if userId == 0 {
			return fmt.Errorf("踢出在线会话必须提供 userId")
		}
		return Online().RemoveSession(ctx, tenantId, userId)
	case "member.record_event":
		return s.writeRuleSystemLog(ctx, tenantId, "会员规则事件", fmt.Sprint(params["event"]), params)
	case "system.notice":
		title := strings.TrimSpace(fmt.Sprint(params["title"]))
		if title == "" {
			title = "规则引擎通知"
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`INSERT INTO admin_notice (id, tenant_id, title, content, type, status, sort, remark, created_by, created_at)
			 VALUES ($1,$2,$3,$4,1,1,0,'规则引擎自动创建',$5,NOW())`,
			utility.GenID(), tenantId, title, fmt.Sprint(params["content"]), userIdFromContext(ctx),
		)
		return err
	case "system.trigger_cron":
		return CronEngine().RunInvokeTarget(ctx, tenantId, strings.TrimSpace(fmt.Sprint(params["invokeTarget"])))
	case "webhook.call":
		url := strings.TrimSpace(fmt.Sprint(params["url"]))
		payload := copyRulePayload(vars)
		if extra, ok := params["payload"].(map[string]any); ok {
			for key, value := range extra {
				payload[key] = value
			}
		}
		return sendHTTPOutput(ctx, map[string]any{
			"url":            url,
			"headers":        params["headers"],
			"timeoutSeconds": params["timeoutSeconds"],
		}, payload)
	case "output.send":
		outputCode := strings.TrimSpace(fmt.Sprint(params["outputCode"]))
		if outputCode == "" {
			outputCode = strings.TrimSpace(fmt.Sprint(params["sinkCode"]))
		}
		if outputCode == "" {
			return fmt.Errorf("输出数据源编码不能为空")
		}
		message := strings.TrimSpace(fmt.Sprint(params["message"]))
		if message == "" {
			message = fmt.Sprintf("规则告警: %s", fmt.Sprint(params["eventType"]))
		}
		payload := copyRulePayload(vars)
		if extra, ok := params["payload"].(map[string]any); ok {
			for key, value := range extra {
				payload[key] = value
			}
		}
		payload["message"] = message
		return s.sendDataIntegrationOutputSource(ctx, tenantId, outputCode, payload)
	case "security.block_ip":
		ip := strings.TrimSpace(fmt.Sprint(params["ip"]))
		if ip == "" {
			ip = strings.TrimSpace(fmt.Sprint(params["sourceIp"]))
		}
		if ip == "" {
			return fmt.Errorf("封禁 IP 不能为空")
		}
		expiresMinutes := toInt64(params["expiresMinutes"])
		expiresExpr := "NULL"
		if expiresMinutes > 0 {
			expiresExpr = fmt.Sprintf("NOW() + INTERVAL '%d minutes'", expiresMinutes)
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx, fmt.Sprintf(`
			INSERT INTO sys_security_ip_block (id, tenant_id, ip, reason, source, expires_at, status, created_by, created_at)
			VALUES ($1,$2,$3,$4,'rule',%s,1,$5,NOW())
			ON CONFLICT (tenant_id, ip) WHERE deleted_at IS NULL
			DO UPDATE SET reason=EXCLUDED.reason, source='rule', expires_at=EXCLUDED.expires_at, status=1, updated_at=NOW()`,
			expiresExpr,
		), utility.GenID(), tenantId, ip, fmt.Sprint(params["reason"]), userIdFromContext(ctx))
		return err
	case "security.lock_account":
		username := strings.TrimSpace(fmt.Sprint(params["username"]))
		userId := toInt64(params["userId"])
		if username == "" && userId == 0 {
			return fmt.Errorf("锁定账号必须提供 username 或 userId")
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx, `
			INSERT INTO sys_security_account_lock (id, tenant_id, username, user_id, reason, expires_at, status, created_by, created_at)
			VALUES ($1,$2,$3,$4,$5,CASE WHEN $6 > 0 THEN NOW() + ($6 || ' minutes')::interval ELSE NULL END,1,$7,NOW())`,
			utility.GenID(), tenantId, username, userId, fmt.Sprint(params["reason"]), toInt64(params["expiresMinutes"]), userIdFromContext(ctx),
		)
		return err
	case "security.force_password_change":
		userId := toInt64(params["userId"])
		username := strings.TrimSpace(fmt.Sprint(params["username"]))
		if userId > 0 {
			_, err := g.DB().Ctx(ctx).Exec(ctx, `UPDATE admin_user SET must_change_password=TRUE, updated_at=NOW() WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, userId, tenantId)
			return err
		}
		if username == "" {
			return fmt.Errorf("强制改密必须提供 username 或 userId")
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx, `UPDATE admin_user SET must_change_password=TRUE, updated_at=NOW() WHERE username=$1 AND tenant_id=$2 AND deleted_at IS NULL`, username, tenantId)
		return err
	case "security.write_event":
		return Security().writeEvent(ctx, SecurityEventRecord{
			TenantId:   tenantId,
			EventType:  fmt.Sprint(params["eventType"]),
			AttackType: fmt.Sprint(params["attackType"]),
			RiskLevel:  fmt.Sprint(params["riskLevel"]),
			RiskScore:  toInt64(params["riskScore"]),
			SourceIp:   fmt.Sprint(params["sourceIp"]),
			Username:   fmt.Sprint(params["username"]),
			UserId:     toInt64(params["userId"]),
			Path:       fmt.Sprint(params["path"]),
			Method:     fmt.Sprint(params["method"]),
			UserAgent:  fmt.Sprint(params["userAgent"]),
			Evidence:   params,
		})
	case "system.write_log":
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`INSERT INTO sys_log (id, tenant_id, title, method, url, ip, user_agent, request_body, response_body, status, duration, user_id, username, created_at)
			 VALUES ($1,$2,$3,'RULE',$4,$5,$6,$7,'',1,0,$8,$9,NOW())`,
			utility.GenID(), tenantId, fmt.Sprint(params["title"]), fmt.Sprint(params["path"]), fmt.Sprint(params["sourceIp"]),
			fmt.Sprint(params["userAgent"]), fmt.Sprint(params["content"]), toInt64(params["userId"]), fmt.Sprint(params["username"]),
		)
		return err
	case "member.add_points", "member.deduct_points":
		return s.executeMemberPointsAction(ctx, tenantId, executorType, params)
	case "member.adjust_level":
		_, err := g.DB().Ctx(ctx).Exec(ctx, `UPDATE tenant_member SET level_id=$1, updated_at=NOW() WHERE id=$2 AND tenant_id=$3 AND deleted_at IS NULL`, toInt64(params["levelId"]), toInt64(params["memberId"]), tenantId)
		return err
	case "member.disable":
		_, err := g.DB().Ctx(ctx).Exec(ctx, `UPDATE tenant_member SET status=0, remark=$1, updated_at=NOW() WHERE id=$2 AND tenant_id=$3 AND deleted_at IS NULL`, fmt.Sprint(params["reason"]), toInt64(params["memberId"]), tenantId)
		return err
	default:
		return fmt.Errorf("不支持的执行器: %s", executorType)
	}
}

func mergeActionParams(params map[string]any, vars map[string]any) map[string]any {
	result := make(map[string]any, len(vars)+len(params))
	for key, value := range vars {
		result[key] = value
	}
	for key, value := range params {
		result[key] = value
	}
	return result
}

func encodeRuleConfig(config map[string]any) string {
	if config == nil {
		return "{}"
	}
	raw, err := json.Marshal(config)
	if err != nil || len(raw) == 0 || string(raw) == "null" {
		return "{}"
	}
	return string(raw)
}

func parseRuleConfig(raw string) map[string]any {
	result := map[string]any{}
	_ = json.Unmarshal([]byte(raw), &result)
	return result
}

func (s *sRule) loadRuleEndpointConfig(ctx context.Context, table string, id int64, tenantId string) (map[string]any, error) {
	var row struct {
		Config string `json:"config"`
	}
	if err := g.DB().Ctx(ctx).Raw(
		fmt.Sprintf(`SELECT config::text AS config FROM %s WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, table),
		id, tenantId,
	).Scan(&row); err != nil {
		return nil, err
	}
	if row.Config == "" {
		return map[string]any{}, nil
	}
	return parseRuleConfig(row.Config), nil
}

func normalizeRuleEndpointConfigLoadError(err error, label string) error {
	if err == nil {
		return nil
	}
	if isNoRowsError(err) {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), label+"不存在或已删除")
	}
	return err
}

func encodeRuleAny(value any) string {
	if value == nil {
		return "{}"
	}
	raw, err := json.Marshal(value)
	if err != nil || len(raw) == 0 || string(raw) == "null" {
		return "{}"
	}
	return string(raw)
}

func parseRuleFields(raw string) []v1.DataIntegrationFieldItem {
	result := []v1.DataIntegrationFieldItem{}
	_ = json.Unmarshal([]byte(raw), &result)
	return result
}

func parseRuleExamples(raw string) []map[string]any {
	result := []map[string]any{}
	_ = json.Unmarshal([]byte(raw), &result)
	return result
}

func parseRuleStringMap(raw string) map[string]string {
	result := map[string]string{}
	_ = json.Unmarshal([]byte(raw), &result)
	return result
}

func validateRuleScopeForCurrentTenant(ctx context.Context, scope string) error {
	if scope == "" {
		return nil
	}
	if scope != "tenant" && scope != "platform" {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "作用域无效")
	}
	if scope == "platform" && tenantIdFromContext(ctx) != "default" {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "只有平台租户可以维护平台规则元数据")
	}
	return nil
}

func tenantIdForRuleScope(ctx context.Context, scope string) string {
	if scope == "platform" {
		return "default"
	}
	return tenantIdFromContext(ctx)
}

func softDeleteRuleMetadata(ctx context.Context, table string, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	now := time.Now()
	for _, id := range ids {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			fmt.Sprintf(`UPDATE %s SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`, table),
			userIdFromContext(ctx), now, id, tenantId,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func setRuleMetadataStatus(ctx context.Context, table string, id int64, status int) error {
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		fmt.Sprintf(`UPDATE %s SET status=$1, updated_by=$2, updated_at=NOW() WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`, table),
		status, userIdFromContext(ctx), id, tenantIdFromContext(ctx),
	)
	return err
}

func copyRulePayload(payload map[string]any) map[string]any {
	result := map[string]any{}
	for key, value := range payload {
		result[key] = value
	}
	return result
}

func ruleConfigString(config map[string]any, key string) string {
	value, ok := config[key]
	if !ok || value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

func ruleConfigBool(config map[string]any, key string) bool {
	return toBool(config[key])
}

func ruleConfigHasStringOrList(config map[string]any, key string) bool {
	switch value := config[key].(type) {
	case []any:
		return len(value) > 0
	case []string:
		return len(value) > 0
	default:
		return ruleConfigString(config, key) != ""
	}
}

func validateDataSourceConfig(sourceType string, config map[string]any) error {
	switch sourceType {
	case "http", "log", "manual":
		return nil
	case "kafka":
		if !ruleConfigHasStringOrList(config, "brokers") {
			return fmt.Errorf("Kafka 数据输入需要配置 brokers")
		}
		if _, err := buildRuleKafkaConfig(config); err != nil {
			return err
		}
	case "s3":
		if ruleConfigString(config, "endpoint") == "" {
			return fmt.Errorf("S3 数据输入需要配置 endpoint")
		}
		if strings.EqualFold(ruleConfigString(config, "credentialMode"), "static") && !ruleS3ConfigHasStaticCredentials(config) {
			return fmt.Errorf("S3 静态凭证需要配置 accessKey、secretKey")
		}
	}
	return nil
}

func validateDataIntegrationCleanTaskConfig(sourceType string, config map[string]any) error {
	switch sourceType {
	case "http", "manual":
		return nil
	case "kafka":
		if ruleConfigString(config, "topic") == "" {
			return fmt.Errorf("Kafka 数据清洗需要配置 topic")
		}
		if normalizeRuleKafkaStartMode(config) == "specific" {
			if _, ok := config["startOffset"]; !ok {
				if _, hasPartitions := config["startOffsets"]; !hasPartitions {
					return fmt.Errorf("Kafka 指定位点消费需要配置 startOffset 或 startOffsets")
				}
			}
		}
	case "s3":
		if ruleConfigString(config, "bucket") == "" {
			return fmt.Errorf("S3 数据清洗需要配置 bucket")
		}
	case "log":
		if ruleConfigString(config, "path") == "" && ruleConfigString(config, "file") == "" {
			return fmt.Errorf("日志数据清洗需要配置 path")
		}
	default:
		return fmt.Errorf("数据输入类型无效")
	}
	return nil
}

func validateDataIntegrationOutputSourceConfig(outputType string, config map[string]any) error {
	switch outputType {
	case "http":
		if ruleConfigString(config, "url") == "" && ruleConfigString(config, "baseUrl") == "" {
			return fmt.Errorf("HTTP 数据输出需要配置 url 或 baseUrl")
		}
	case "feishu", "lark":
		if ruleConfigString(config, "webhook") == "" {
			return fmt.Errorf("飞书数据输出需要配置 webhook")
		}
	case "kafka":
		if !ruleConfigHasStringOrList(config, "brokers") {
			return fmt.Errorf("Kafka 数据输出需要配置 brokers")
		}
		if _, err := buildRuleKafkaConfig(config); err != nil {
			return err
		}
	case "s3":
		if ruleConfigString(config, "endpoint") == "" {
			return fmt.Errorf("S3 数据输出需要配置 endpoint")
		}
		if strings.EqualFold(ruleConfigString(config, "credentialMode"), "static") && !ruleS3ConfigHasStaticCredentials(config) {
			return fmt.Errorf("S3 静态凭证需要配置 accessKey、secretKey")
		}
	case "elasticsearch", "opensearch":
		if ruleConfigString(config, "baseUrl") == "" && ruleConfigString(config, "url") == "" {
			return fmt.Errorf("%s 数据输出需要配置 baseUrl", strings.ToUpper(outputType))
		}
	case "splunk":
		if ruleConfigString(config, "hecUrl") == "" && ruleConfigString(config, "url") == "" {
			return fmt.Errorf("Splunk 数据输出需要配置 HEC URL")
		}
		if ruleConfigString(config, "token") == "" {
			return fmt.Errorf("Splunk 数据输出需要配置 HEC token")
		}
	case "log":
		return nil
	}
	return nil
}

func validateRuleOutputRouteConfig(sinkType string, config map[string]any) error {
	switch sinkType {
	case "kafka":
		if ruleConfigString(config, "topic") == "" {
			return fmt.Errorf("Kafka 输出任务需要配置 topic")
		}
	case "http":
		return nil
	case "feishu", "lark":
		return nil
	case "log":
		return nil
	case "s3":
		if ruleConfigString(config, "bucket") == "" {
			return fmt.Errorf("S3 输出任务需要配置 bucket")
		}
	case "elasticsearch", "opensearch":
		if ruleConfigString(config, "index") == "" {
			return fmt.Errorf("%s 输出任务需要配置 index", strings.ToUpper(sinkType))
		}
	case "splunk":
		return nil
	default:
		return fmt.Errorf("数据输出类型无效")
	}
	return nil
}

func verifyDataSourceToken(ctx context.Context, reqToken string, config map[string]any) bool {
	expected := ruleConfigString(config, "token")
	if expected == "" {
		return true
	}
	token := strings.TrimSpace(reqToken)
	if token == "" {
		if r := g.RequestFromCtx(ctx); r != nil {
			token = strings.TrimSpace(r.GetHeader("X-Rule-Token"))
		}
	}
	return hmac.Equal([]byte(token), []byte(expected))
}

func (s *sRule) sendDataIntegrationOutputSource(ctx context.Context, tenantId, outputCode string, payload map[string]any) error {
	return s.sendDataIntegrationOutputSourceWithConfig(ctx, tenantId, outputCode, payload, nil)
}

func (s *sRule) sendDataIntegrationOutputSourceWithConfig(ctx context.Context, tenantId, outputCode string, payload map[string]any, overrideConfig map[string]any) error {
	var outputSource struct {
		Id       int64  `json:"id"`
		Code     string `json:"code"`
		SinkType string `json:"sink_type"`
		Config   string `json:"config"`
	}
	if err := g.DB().Ctx(ctx).Raw(`
		SELECT id, code, sink_type, config::text AS config
		  FROM sys_data_integration_output_source
		 WHERE tenant_id=$1 AND code=$2 AND status=1 AND deleted_at IS NULL
		 LIMIT 1`, tenantId, outputCode).Scan(&outputSource); err != nil {
		return err
	}
	if outputSource.Id == 0 {
		return fmt.Errorf("数据输出不存在或已停用: %s", outputCode)
	}
	config, err := decryptRuleEndpointConfig(parseRuleConfig(outputSource.Config), ruleConfigAesKey(ctx))
	if err != nil {
		return err
	}
	config = mergeRuleConnectorConfig(config, overrideConfig)
	status := "success"
	errorText := ""
	if err := sendOutputPayload(ctx, outputSource.SinkType, config, payload); err != nil {
		status = "failed"
		errorText = err.Error()
	}
	payloadJSON := encodeRuleConfig(payload)
	if _, err := g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO sys_rule_output_log
		    (id, tenant_id, sink_id, sink_code, sink_type, event_type, payload, status, error, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,CAST($7 AS jsonb),$8,$9,NOW())`,
		utility.GenID(), tenantId, outputSource.Id, outputSource.Code, outputSource.SinkType, fmt.Sprint(payload["eventType"]), payloadJSON, status, errorText,
	); err != nil {
		return err
	}
	if errorText != "" {
		return fmt.Errorf("%s", errorText)
	}
	return nil
}

func (s *sRule) sendOutputRoute(ctx context.Context, tenantId, routeCode string, payload map[string]any) error {
	return s.sendOutputRouteWithConfig(ctx, tenantId, routeCode, payload, nil)
}

func (s *sRule) sendOutputRouteWithConfig(ctx context.Context, tenantId, routeCode string, payload map[string]any, overrideConfig map[string]any) error {
	var route struct {
		Id         int64  `json:"id"`
		Code       string `json:"code"`
		EventType  string `json:"event_type"`
		Config     string `json:"config"`
		SinkId     int64  `json:"sink_id"`
		SinkCode   string `json:"sink_code"`
		SinkType   string `json:"sink_type"`
		SinkConfig string `json:"sink_config"`
	}
	if err := g.DB().Ctx(ctx).Raw(`
		SELECT r.id, r.code, r.event_type, r.config::text AS config,
		       s.id AS sink_id, s.code AS sink_code, s.sink_type, s.config::text AS sink_config
		  FROM sys_rule_output_route r
		  INNER JOIN sys_data_integration_output_source s ON s.id=r.sink_id AND s.tenant_id=r.tenant_id AND s.status=1 AND s.deleted_at IS NULL
		 WHERE r.tenant_id=$1 AND r.code=$2 AND r.status=1 AND r.deleted_at IS NULL`, tenantId, routeCode).Scan(&route); err != nil {
		return err
	}
	if route.Id == 0 {
		return fmt.Errorf("输出任务不存在或已停用: %s", routeCode)
	}
	if route.EventType != "" && route.EventType != fmt.Sprint(payload["eventType"]) {
		return fmt.Errorf("输出任务事件模型不匹配: %s", route.EventType)
	}
	sinkConfig, err := decryptRuleEndpointConfig(parseRuleConfig(route.SinkConfig), ruleConfigAesKey(ctx))
	if err != nil {
		return err
	}
	routeConfig, err := decryptRuleEndpointConfig(parseRuleConfig(route.Config), ruleConfigAesKey(ctx))
	if err != nil {
		return err
	}
	config := mergeRuleOutputRouteConfig(route.SinkType, sinkConfig, routeConfig, overrideConfig)
	status := "success"
	errorText := ""
	if err := sendOutputPayload(ctx, route.SinkType, config, payload); err != nil {
		status = "failed"
		errorText = err.Error()
	}
	payloadJSON := encodeRuleConfig(payload)
	if _, err := g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO sys_rule_output_log
		    (id, tenant_id, sink_id, sink_code, sink_type, event_type, payload, status, error, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,CAST($7 AS jsonb),$8,$9,NOW())`,
		utility.GenID(), tenantId, route.SinkId, route.SinkCode, route.SinkType, fmt.Sprint(payload["eventType"]), payloadJSON, status, errorText,
	); err != nil {
		return err
	}
	if errorText != "" {
		return fmt.Errorf("%s", errorText)
	}
	return nil
}

func sendOutputPayload(ctx context.Context, sinkType string, config map[string]any, payload map[string]any) error {
	if err := validateDataIntegrationOutputSourceConfig(sinkType, config); err != nil {
		return err
	}
	switch sinkType {
	case "http":
		return sendHTTPOutput(ctx, config, payload)
	case "feishu", "lark":
		return sendFeishuOutput(ctx, config, payload)
	case "kafka":
		return sendKafkaOutput(ctx, config, payload)
	case "log":
		return sendLogOutput(ctx, config, payload)
	case "s3":
		return sendS3Output(ctx, config, payload)
	case "elasticsearch", "opensearch":
		return sendSearchOutput(ctx, sinkType, config, payload)
	case "splunk":
		return sendSplunkOutput(ctx, config, payload)
	default:
		return fmt.Errorf("数据输出类型无效")
	}
}

func sendHTTPOutput(ctx context.Context, config map[string]any, payload map[string]any) error {
	url := resolveHTTPOutputURL(config)
	if !strings.HasPrefix(strings.ToLower(url), "https://") && !ruleConfigBool(config, "allowInsecure") {
		return fmt.Errorf("HTTP 数据输出默认只允许 HTTPS，开发环境可显式配置 allowInsecure")
	}
	return postJSON(ctx, url, config, payload)
}

func resolveHTTPOutputURL(config map[string]any) string {
	url := ruleConfigString(config, "url")
	if url != "" {
		return url
	}
	baseURL := strings.TrimRight(ruleConfigString(config, "baseUrl"), "/")
	path := strings.TrimSpace(ruleConfigString(config, "path"))
	if baseURL == "" {
		return ""
	}
	if path == "" {
		return baseURL
	}
	return baseURL + "/" + strings.TrimLeft(path, "/")
}

func mergeRuleOutputRouteConfig(sinkType string, sinkConfig map[string]any, routeConfig map[string]any, overrides ...map[string]any) map[string]any {
	config := mergeRuleConnectorConfig(sinkConfig, routeConfig)
	for _, override := range overrides {
		config = mergeRuleConnectorConfig(config, override)
	}
	if sinkType == "http" {
		config["url"] = resolveHTTPOutputURL(config)
	}
	return config
}

func sendFeishuOutput(ctx context.Context, config map[string]any, payload map[string]any) error {
	webhook := ruleConfigString(config, "webhook")
	message := ruleConfigString(payload, "message")
	if message == "" {
		message = "Vogo 规则引擎告警"
	}
	if template := ruleConfigString(config, "messageTemplate"); template != "" {
		message = strings.ReplaceAll(template, "{{message}}", message)
		message = strings.ReplaceAll(message, "{{eventType}}", fmt.Sprint(payload["eventType"]))
		message = strings.ReplaceAll(message, "{{tenantId}}", fmt.Sprint(payload["tenantId"]))
	}
	body := map[string]any{
		"msg_type": "text",
		"content":  map[string]any{"text": message},
	}
	if secret := ruleConfigString(config, "secret"); secret != "" {
		timestamp := fmt.Sprint(time.Now().Unix())
		body["timestamp"] = timestamp
		body["sign"] = signFeishuBot(timestamp, secret)
	}
	return postJSON(ctx, webhook, config, body)
}

func postJSON(ctx context.Context, url string, config map[string]any, payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if headers, ok := config["headers"].(map[string]any); ok {
		for key, value := range headers {
			req.Header.Set(key, fmt.Sprint(value))
		}
	}
	timeout := time.Duration(toInt64(config["timeoutSeconds"])) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	resp, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("数据输出 HTTP 状态码异常: %d %s", resp.StatusCode, string(body))
	}
	return nil
}

func (s *sRule) executeMemberPointsAction(ctx context.Context, tenantId, actionType string, params map[string]any) error {
	memberId := toInt64(params["memberId"])
	points := toInt64(params["points"])
	if memberId == 0 || points <= 0 {
		return fmt.Errorf("会员积分动作必须提供 memberId 和正数 points")
	}
	if actionType == "member.deduct_points" {
		points = -points
	}
	var balance int64
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		value, err := tx.Ctx(ctx).Raw(`UPDATE tenant_member SET points=points+$1, updated_at=NOW() WHERE id=$2 AND tenant_id=$3 AND deleted_at IS NULL RETURNING points`, points, memberId, tenantId).Value()
		if err != nil {
			return err
		}
		balance = value.Int64()
		_, err = tx.ExecContext(ctx,
			`INSERT INTO tenant_member_points_log (id, tenant_id, member_id, change_type, points, balance, reason, created_by, created_at)
			 VALUES ($1,$2,$3,'rule',$4,$5,$6,$7,NOW())`,
			utility.GenID(), tenantId, memberId, points, balance, fmt.Sprint(params["reason"]), userIdFromContext(ctx),
		)
		return err
	})
	return err
}

func (s *sRule) writeRuleSystemLog(ctx context.Context, tenantId, title, content string, params map[string]any) error {
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO sys_log (id, tenant_id, title, method, url, ip, user_agent, request_body, response_body, status, duration, user_id, username, created_at)
		 VALUES ($1,$2,$3,'RULE',$4,$5,$6,$7,'',1,0,$8,$9,NOW())`,
		utility.GenID(), tenantId, title, fmt.Sprint(params["path"]), fmt.Sprint(params["sourceIp"]),
		fmt.Sprint(params["userAgent"]), content, toInt64(params["userId"]), fmt.Sprint(params["username"]),
	)
	return err
}

func (s *sRule) writeRuleSecurityEvent(ctx context.Context, tenantId, attackType, reason string, params map[string]any) error {
	riskLevel := strings.TrimSpace(fmt.Sprint(params["riskLevel"]))
	if riskLevel == "" {
		riskLevel = "medium"
	}
	return Security().writeEvent(ctx, SecurityEventRecord{
		TenantId:   tenantId,
		EventType:  fmt.Sprint(params["eventType"]),
		AttackType: attackType,
		RiskLevel:  riskLevel,
		RiskScore:  toInt64(params["riskScore"]),
		SourceIp:   fmt.Sprint(params["sourceIp"]),
		Username:   fmt.Sprint(params["username"]),
		UserId:     toInt64(params["userId"]),
		Path:       fmt.Sprint(params["path"]),
		Method:     fmt.Sprint(params["method"]),
		UserAgent:  fmt.Sprint(params["userAgent"]),
		Evidence: map[string]any{
			"reason": reason,
			"params": params,
		},
	})
}

func (s *sRule) recordExecutionLog(ctx context.Context, tenantId string, ruleId int64, eventType, decision string, matched bool, input map[string]any, output any, actionResult any, evalErr error, duration time.Duration) error {
	inputJSON, _ := json.Marshal(input)
	outputJSON, _ := json.Marshal(output)
	actionJSON, _ := json.Marshal(actionResult)
	errText := ""
	if evalErr != nil {
		errText = evalErr.Error()
	}
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO sys_rule_execution_log
		    (id, tenant_id, rule_id, event_type, decision, matched, input, output, action_result, error, duration, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,CAST($7 AS jsonb),CAST($8 AS jsonb),CAST($9 AS jsonb),$10,$11,NOW())`,
		utility.GenID(), tenantId, ruleId, eventType, decision, matched, string(inputJSON), string(outputJSON), string(actionJSON), errText, int(duration.Milliseconds()),
	)
	return err
}
