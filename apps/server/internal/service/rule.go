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
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/google/cel-go/cel"
	"github.com/google/cel-go/common/types"
	"github.com/google/cel-go/common/types/ref"

	v1 "vogo/api/admin/strategy"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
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

var ruleActionDefinitions = []v1.StrategyActionDefinition{
	{ActionType: "member.add_points", ExecutorType: "member.add_points", Group: "member", Title: "增加会员积分", Description: "按 memberId 增加积分并写入积分流水", ParamSchema: map[string]string{"memberId": "int", "points": "int", "reason": "string"}, Status: 1},
	{ActionType: "member.deduct_points", ExecutorType: "member.deduct_points", Group: "member", Title: "扣减会员积分", Description: "按 memberId 扣减积分并写入积分流水", ParamSchema: map[string]string{"memberId": "int", "points": "int", "reason": "string"}, Status: 1},
	{ActionType: "member.adjust_level", ExecutorType: "member.adjust_level", Group: "member", Title: "调整会员等级", ParamSchema: map[string]string{"memberId": "int", "levelId": "int"}, Status: 1},
	{ActionType: "member.disable", ExecutorType: "member.disable", Group: "member", Title: "停用会员", ParamSchema: map[string]string{"memberId": "int", "reason": "string"}, Status: 1},
	{ActionType: "member.record_event", ExecutorType: "member.record_event", Group: "member", Title: "记录会员事件", ParamSchema: map[string]string{"memberId": "int", "event": "string"}, Status: 1},
	{ActionType: "system.notice", ExecutorType: "system.notice", Group: "system", Title: "发送通知公告", ParamSchema: map[string]string{"title": "string", "content": "string"}, Status: 1},
	{ActionType: "system.trigger_cron", ExecutorType: "system.trigger_cron", Group: "system", Title: "触发定时任务", AsyncOnly: true, ParamSchema: map[string]string{"cronId": "int", "invokeTarget": "string"}, Status: 1},
	{ActionType: "system.write_log", ExecutorType: "system.write_log", Group: "system", Title: "写系统日志", ParamSchema: map[string]string{"title": "string", "content": "string"}, Status: 1},
	{ActionType: "webhook.call", ExecutorType: "webhook.call", Group: "system", Title: "调用 HTTPS Webhook", Description: "只允许异步 HTTPS Webhook", AsyncOnly: true, ParamSchema: map[string]string{"url": "string", "method": "string", "timeoutSeconds": "int"}, Status: 1},
	{ActionType: "output.send", ExecutorType: "output.send", Group: "output", Title: "发送到输出目标", Description: "将策略命中的告警发送到 HTTP/Kafka/飞书等输出目标", ParamSchema: map[string]string{"sinkCode": "string", "message": "string", "payload": "object"}, Status: 1},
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

var allowedStrategyActionSet = func() map[string]struct{} {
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

func isAllowedStrategyAction(actionType string) bool {
	_, ok := allowedStrategyActionSet[strings.TrimSpace(actionType)]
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

func isAllowedDataIntegrationSinkType(sinkType string) bool {
	switch strings.ToLower(strings.TrimSpace(sinkType)) {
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

func findStrategyActionDefinition(actionType string) (v1.StrategyActionDefinition, bool) {
	actionType = strings.TrimSpace(actionType)
	for _, item := range ruleActionDefinitions {
		if item.ActionType == actionType {
			return item, true
		}
	}
	return v1.StrategyActionDefinition{}, false
}

func ruleActionDefinitionEnabled(definition v1.StrategyActionDefinition) bool {
	return strings.TrimSpace(definition.ActionType) != "" && definition.Status != 0
}

func ruleActionExecutorAllowed(definition v1.StrategyActionDefinition) bool {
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

func (s *sRule) loadActionDefinitions(ctx context.Context, where string, args ...interface{}) (v1.StrategyActionListRes, error) {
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
	items := make(v1.StrategyActionListRes, 0, len(rows))
	for _, row := range rows {
		items = append(items, v1.StrategyActionDefinition{
			Id: row.Id, TenantId: row.TenantId, Scope: row.Scope, ActionType: row.ActionType, ExecutorType: row.ExecutorType,
			Group: row.Group, Title: row.Title, Description: row.Description, AsyncOnly: row.AsyncOnly,
			ParamSchema: parseRuleStringMap(row.ParamSchema), ConfigSchema: parseRuleConfig(row.ConfigSchema),
			Status: row.Status, Remark: row.Remark, CreatedAt: row.CreatedAt,
		})
	}
	return items, nil
}

func (s *sRule) loadActionDefinition(ctx context.Context, tenantId, actionType string) (v1.StrategyActionDefinition, bool, error) {
	items, err := s.loadActionDefinitions(ctx,
		"deleted_at IS NULL AND status=1 AND action_type=$1 AND ((scope='platform' AND tenant_id='default') OR tenant_id=$2)",
		strings.TrimSpace(actionType), tenantId,
	)
	if err != nil {
		if item, ok := findStrategyActionDefinition(actionType); ok {
			return item, true, nil
		}
		return v1.StrategyActionDefinition{}, false, err
	}
	for _, item := range items {
		if ruleActionDefinitionEnabled(item) && ruleActionExecutorAllowed(item) {
			return item, true, nil
		}
	}
	return v1.StrategyActionDefinition{}, false, nil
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

func (s *sRule) SetList(ctx context.Context, req *v1.StrategySetListReq) (*v1.StrategySetListRes, error) {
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
	var items []v1.StrategySetItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.StrategySetItem{}
	}
	return &v1.StrategySetListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) SetEdit(ctx context.Context, req *v1.StrategySetEditReq) (*v1.StrategySetEditRes, error) {
	currentTenantId := tenantIdFromContext(ctx)
	tenantId := currentTenantId
	if req.Scope == "" {
		req.Scope = "tenant"
	}
	if req.Scope == "platform" {
		if currentTenantId != "default" {
			return nil, gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "只有平台租户可以维护平台策略集")
		}
		tenantId = "default"
	}
	if req.Scope != "tenant" && req.Scope != "platform" {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "策略集作用域无效")
	}
	if req.Scene == "" {
		req.Scene = "risk"
	}
	id := req.Id
	if id > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "sys_rule_set", "rs", id); err != nil {
			return nil, err
		}
		_, err := dao.SysRuleSet.Ctx(ctx).
			Where(do.SysRuleSet{Id: id, TenantId: tenantId}).
			Data(do.SysRuleSet{
				Scope:     req.Scope,
				Name:      req.Name,
				Code:      req.Code,
				Scene:     req.Scene,
				Status:    req.Status,
				Sort:      req.Sort,
				Remark:    req.Remark,
				UpdatedBy: userIdFromContext(ctx),
			}).
			Update()
		return &v1.StrategySetEditRes{Id: id}, err
	}
	id = utility.GenID()
	_, err := dao.SysRuleSet.Ctx(ctx).Data(do.SysRuleSet{
		Id:        id,
		TenantId:  tenantId,
		Scope:     req.Scope,
		Name:      req.Name,
		Code:      req.Code,
		Scene:     req.Scene,
		Status:    req.Status,
		Sort:      req.Sort,
		Remark:    req.Remark,
		CreatedBy: userIdFromContext(ctx),
	}).Insert()
	return &v1.StrategySetEditRes{Id: id}, err
}

func (s *sRule) SetDelete(ctx context.Context, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	for _, id := range ids {
		if err := checkCreatorDataScopeAccess(ctx, "sys_rule_set", "rs", id); err != nil {
			return err
		}
		if _, err := dao.SysRuleSet.Ctx(ctx).
			Where(do.SysRuleSet{Id: id, TenantId: tenantId}).
			Data(do.SysRuleSet{DeletedBy: userIdFromContext(ctx)}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.SysRuleSet.Ctx(ctx).
			Where(do.SysRuleSet{Id: id, TenantId: tenantId}).
			Delete(); err != nil {
			return err
		}
	}
	return nil
}

func (s *sRule) SetSetStatus(ctx context.Context, id int64, status int) error {
	if err := checkCreatorDataScopeAccess(ctx, "sys_rule_set", "rs", id); err != nil {
		return err
	}
	_, err := dao.SysRuleSet.Ctx(ctx).
		Where(do.SysRuleSet{Id: id, TenantId: tenantIdFromContext(ctx)}).
		Data(do.SysRuleSet{Status: status, UpdatedBy: userIdFromContext(ctx)}).
		Update()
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
		_, err := dao.SysDataIntegrationSource.Ctx(ctx).
			Where(do.SysDataIntegrationSource{Id: id, TenantId: tenantIdFromContext(ctx)}).
			Data(do.SysDataIntegrationSource{
				Name:       req.Name,
				Code:       req.Code,
				SourceType: sourceType,
				Config:     gjson.New(configJSON),
				Status:     req.Status,
				Remark:     req.Remark,
				UpdatedBy:  userIdFromContext(ctx),
			}).
			Update()
		if err != nil {
			return nil, err
		}
		DataIntegrationRunner().RefreshNow(ctx)
		return &v1.DataIntegrationSourceEditRes{Id: id}, nil
	}
	id = utility.GenID()
	_, err = dao.SysDataIntegrationSource.Ctx(ctx).Data(do.SysDataIntegrationSource{
		Id:         id,
		TenantId:   tenantIdFromContext(ctx),
		Name:       req.Name,
		Code:       req.Code,
		SourceType: sourceType,
		Config:     gjson.New(configJSON),
		Status:     req.Status,
		Remark:     req.Remark,
		CreatedBy:  userIdFromContext(ctx),
	}).Insert()
	if err != nil {
		return nil, err
	}
	DataIntegrationRunner().RefreshNow(ctx)
	return &v1.DataIntegrationSourceEditRes{Id: id}, nil
}

func (s *sRule) DataSourceDelete(ctx context.Context, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	for _, id := range ids {
		if err := checkCreatorDataScopeAccess(ctx, "sys_data_integration_source", "ds", id); err != nil {
			return err
		}
		if _, err := dao.SysDataIntegrationSource.Ctx(ctx).
			Where(do.SysDataIntegrationSource{Id: id, TenantId: tenantId}).
			Data(do.SysDataIntegrationSource{DeletedBy: userIdFromContext(ctx)}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.SysDataIntegrationSource.Ctx(ctx).
			Where(do.SysDataIntegrationSource{Id: id, TenantId: tenantId}).
			Delete(); err != nil {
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
	_, err := dao.SysDataIntegrationSource.Ctx(ctx).
		Where(do.SysDataIntegrationSource{Id: id, TenantId: tenantIdFromContext(ctx)}).
		Data(do.SysDataIntegrationSource{Status: status, UpdatedBy: userIdFromContext(ctx)}).
		Update()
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
	err := dao.SysDataIntegrationSource.Ctx(ctx).
		Fields("id, code, source_type AS endpoint_type").
		Where(do.SysDataIntegrationSource{Id: sourceId, TenantId: tenantIdFromContext(ctx), Status: 1}).
		Scan(&row)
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

func (s *sRule) loadDataIntegrationSinkMeta(ctx context.Context, sinkId int64) (ruleEndpointMeta, error) {
	var row ruleEndpointMeta
	err := dao.SysDataIntegrationSink.Ctx(ctx).
		Fields("id, code, sink_type AS endpoint_type").
		Where(do.SysDataIntegrationSink{Id: sinkId, TenantId: tenantIdFromContext(ctx), Status: 1}).
		Scan(&row)
	if err != nil {
		if isNoRowsError(err) {
			return row, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "输出目标不存在或已停用")
		}
		return row, err
	}
	if row.Id == 0 {
		return row, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "输出目标不存在或已停用")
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
		_, err := dao.SysDataIntegrationCleanTask.Ctx(ctx).
			Where(do.SysDataIntegrationCleanTask{Id: id, TenantId: tenantIdFromContext(ctx)}).
			Data(do.SysDataIntegrationCleanTask{
				SourceId:         req.SourceId,
				Name:             req.Name,
				Code:             req.Code,
				EventType:        eventType,
				Config:           gjson.New(configJSON),
				CleanEnabled:     req.CleanEnabled,
				CleanConfig:      gjson.New(cleanConfigJSON),
				CleanErrorPolicy: cleanErrorPolicy,
				DispatchConfig:   gjson.New(dispatchConfigJSON),
				Status:           req.Status,
				Remark:           req.Remark,
				UpdatedBy:        userIdFromContext(ctx),
			}).
			Update()
		if err != nil {
			return nil, err
		}
		DataIntegrationRunner().RefreshNow(ctx)
		return &v1.DataIntegrationCleanTaskEditRes{Id: id}, nil
	}
	id = utility.GenID()
	_, err = dao.SysDataIntegrationCleanTask.Ctx(ctx).Data(do.SysDataIntegrationCleanTask{
		Id:               id,
		TenantId:         tenantIdFromContext(ctx),
		SourceId:         req.SourceId,
		Name:             req.Name,
		Code:             req.Code,
		EventType:        eventType,
		Config:           gjson.New(configJSON),
		CleanEnabled:     req.CleanEnabled,
		CleanConfig:      gjson.New(cleanConfigJSON),
		CleanErrorPolicy: cleanErrorPolicy,
		DispatchConfig:   gjson.New(dispatchConfigJSON),
		Status:           req.Status,
		Remark:           req.Remark,
		CreatedBy:        userIdFromContext(ctx),
	}).Insert()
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
	for _, id := range ids {
		if _, err := dao.SysDataIntegrationCleanTask.Ctx(ctx).
			Where(do.SysDataIntegrationCleanTask{Id: id, TenantId: tenantId}).
			Data(do.SysDataIntegrationCleanTask{DeletedBy: userIdFromContext(ctx)}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.SysDataIntegrationCleanTask.Ctx(ctx).
			Where(do.SysDataIntegrationCleanTask{Id: id, TenantId: tenantId}).
			Delete(); err != nil {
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
		_, err := dao.SysDataIntegrationCleanTask.Ctx(ctx).
			Where(do.SysDataIntegrationCleanTask{Id: id, TenantId: tenantId}).
			Data(do.SysDataIntegrationCleanTask{Status: req.Status, UpdatedBy: userIdFromContext(ctx)}).
			Update()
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

func (s *sRule) SinkList(ctx context.Context, req *v1.DataIntegrationSinkListReq) (*v1.DataIntegrationSinkListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "sink.tenant_id = $1 AND sink.deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.Keyword != "" {
		where += fmt.Sprintf(" AND (sink.name ILIKE $%d OR sink.code ILIKE $%d)", argIdx, argIdx)
		args = append(args, "%"+strings.TrimSpace(req.Keyword)+"%")
		argIdx++
	}
	if req.SinkType != "" {
		where += fmt.Sprintf(" AND sink.sink_type = $%d", argIdx)
		args = append(args, strings.ToLower(strings.TrimSpace(req.SinkType)))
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
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_data_integration_sink sink"+creatorJoin+" WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT sink.id, sink.tenant_id, sink.name, sink.code, sink.sink_type, sink.config::text AS config, sink.status, sink.remark, sink.created_at
		  FROM sys_data_integration_sink sink
		  `+creatorJoin+`
		 WHERE %s
		 ORDER BY sink.created_at DESC, sink.id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var rows []struct {
		Id        int64  `json:"id"`
		TenantId  string `json:"tenant_id"`
		Name      string `json:"name"`
		Code      string `json:"code"`
		SinkType  string `json:"sink_type"`
		Config    string `json:"config"`
		Status    int    `json:"status"`
		Remark    string `json:"remark"`
		CreatedAt string `json:"created_at"`
	}
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]v1.DataIntegrationSinkItem, 0, len(rows))
	for _, row := range rows {
		config := maskRuleEndpointConfig(parseRuleConfig(row.Config))
		items = append(items, v1.DataIntegrationSinkItem{
			Id: row.Id, TenantId: row.TenantId, Name: row.Name, Code: row.Code, SinkType: row.SinkType,
			Config: config, Status: row.Status, Remark: row.Remark, CreatedAt: row.CreatedAt,
		})
	}
	return &v1.DataIntegrationSinkListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) SinkEdit(ctx context.Context, req *v1.DataIntegrationSinkEditReq) (*v1.DataIntegrationSinkEditRes, error) {
	sinkType := strings.ToLower(strings.TrimSpace(req.SinkType))
	if !isAllowedDataIntegrationSinkType(sinkType) {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "输出目标类型无效")
	}
	config := req.Config
	id := req.Id
	if id > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "sys_data_integration_sink", "sink", id); err != nil {
			return nil, err
		}
		current, err := s.loadRuleEndpointConfig(ctx, "sys_data_integration_sink", id, tenantIdFromContext(ctx))
		if err != nil {
			return nil, normalizeRuleEndpointConfigLoadError(err, "输出目标")
		}
		config = mergeMaskedRuleEndpointConfig(current, config)
	}
	encryptedConfig, err := encryptRuleEndpointConfig(config, ruleConfigAesKey(ctx))
	if err != nil {
		return nil, err
	}
	configJSON := encodeRuleConfig(encryptedConfig)
	if id > 0 {
		_, err := dao.SysDataIntegrationSink.Ctx(ctx).
			Where(do.SysDataIntegrationSink{Id: id, TenantId: tenantIdFromContext(ctx)}).
			Data(do.SysDataIntegrationSink{
				Name:      req.Name,
				Code:      req.Code,
				SinkType:  sinkType,
				Config:    gjson.New(configJSON),
				Status:    req.Status,
				Remark:    req.Remark,
				UpdatedBy: userIdFromContext(ctx),
			}).
			Update()
		return &v1.DataIntegrationSinkEditRes{Id: id}, err
	}
	id = utility.GenID()
	_, err = dao.SysDataIntegrationSink.Ctx(ctx).Data(do.SysDataIntegrationSink{
		Id:        id,
		TenantId:  tenantIdFromContext(ctx),
		Name:      req.Name,
		Code:      req.Code,
		SinkType:  sinkType,
		Config:    gjson.New(configJSON),
		Status:    req.Status,
		Remark:    req.Remark,
		CreatedBy: userIdFromContext(ctx),
	}).Insert()
	return &v1.DataIntegrationSinkEditRes{Id: id}, err
}

func (s *sRule) SinkDelete(ctx context.Context, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	for _, id := range ids {
		if err := checkCreatorDataScopeAccess(ctx, "sys_data_integration_sink", "sink", id); err != nil {
			return err
		}
		if _, err := dao.SysDataIntegrationSink.Ctx(ctx).
			Where(do.SysDataIntegrationSink{Id: id, TenantId: tenantId}).
			Data(do.SysDataIntegrationSink{DeletedBy: userIdFromContext(ctx)}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.SysDataIntegrationSink.Ctx(ctx).
			Where(do.SysDataIntegrationSink{Id: id, TenantId: tenantId}).
			Delete(); err != nil {
			return err
		}
	}
	return nil
}

func (s *sRule) SetSinkStatus(ctx context.Context, id int64, status int) error {
	if err := checkCreatorDataScopeAccess(ctx, "sys_data_integration_sink", "sink", id); err != nil {
		return err
	}
	_, err := dao.SysDataIntegrationSink.Ctx(ctx).
		Where(do.SysDataIntegrationSink{Id: id, TenantId: tenantIdFromContext(ctx)}).
		Data(do.SysDataIntegrationSink{Status: status, UpdatedBy: userIdFromContext(ctx)}).
		Update()
	return err
}

func (s *sRule) SinkTest(ctx context.Context, req *v1.DataIntegrationSinkTestReq) (*v1.DataIntegrationSinkTestRes, error) {
	sinkType := strings.ToLower(strings.TrimSpace(req.SinkType))
	if !isAllowedDataIntegrationSinkType(sinkType) {
		return &v1.DataIntegrationSinkTestRes{Success: false, Message: "输出目标类型无效"}, nil
	}
	if err := validateDataIntegrationSinkConfig(sinkType, req.Config); err != nil {
		return &v1.DataIntegrationSinkTestRes{Success: false, Message: err.Error()}, nil
	}
	message := strings.TrimSpace(req.Message)
	if message == "" {
		message = "Vogo 策略引擎测试告警"
	}
	if err := sendOutputPayload(ctx, sinkType, req.Config, map[string]any{"message": message}); err != nil {
		return &v1.DataIntegrationSinkTestRes{Success: false, Message: err.Error()}, nil
	}
	return &v1.DataIntegrationSinkTestRes{Success: true, Message: "输出目标测试成功"}, nil
}

func (s *sRule) Ingest(ctx context.Context, req *v1.DataIntegrationIngestReq) (*v1.DataIntegrationIngestRes, error) {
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
	return &v1.DataIntegrationIngestRes{
		Decision: string(result.Decision),
		Reason:   result.Reason,
		EventId:  eventId,
		RuleIds:  stringifyInt64Slice(result.MatchedRuleIds),
	}, nil
}

func (s *sRule) List(ctx context.Context, req *v1.StrategyListReq) (*v1.StrategyListRes, error) {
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
	items := make([]v1.StrategyItem, 0, len(rows))
	for _, row := range rows {
		conditionJson := map[string]any{}
		_ = json.Unmarshal([]byte(row.ConditionJson), &conditionJson)
		items = append(items, v1.StrategyItem{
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
	return &v1.StrategyListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) Edit(ctx context.Context, req *v1.StrategyEditReq) (*v1.StrategyEditRes, error) {
	if err := s.validateStrategyEdit(ctx, req); err != nil {
		return nil, err
	}
	currentTenantId := tenantIdFromContext(ctx)
	tenantId := currentTenantId
	if req.Scope == "platform" {
		if currentTenantId != "default" {
			return nil, gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "只有平台租户可以维护平台策略")
		}
		tenantId = "default"
	}
	userId := userIdFromContext(ctx)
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
			_, err := dao.SysRule.Ctx(ctx).TX(tx).
				Where(do.SysRule{Id: ruleId, TenantId: tenantId}).
				Data(do.SysRule{
					SetId:               req.SetId,
					Scope:               req.Scope,
					Name:                req.Name,
					Code:                req.Code,
					EventType:           req.EventType,
					DecisionType:        req.DecisionType,
					Decision:            req.Decision,
					ConditionExpression: req.ConditionExpression,
					ConditionJson:       gjson.New(string(conditionJSON)),
					Priority:            req.Priority,
					StopOnMatch:         req.StopOnMatch,
					Status:              req.Status,
					Remark:              req.Remark,
					UpdatedBy:           userId,
				}).
				Update()
			if err != nil {
				return err
			}
			if _, err := dao.SysRuleAction.Ctx(ctx).TX(tx).
				Where(do.SysRuleAction{RuleId: ruleId, TenantId: tenantId}).
				Unscoped().
				Delete(); err != nil {
				return err
			}
		} else {
			ruleId = utility.GenID()
			_, err := dao.SysRule.Ctx(ctx).TX(tx).Data(do.SysRule{
				Id:                  ruleId,
				TenantId:            tenantId,
				SetId:               req.SetId,
				Scope:               req.Scope,
				Name:                req.Name,
				Code:                req.Code,
				EventType:           req.EventType,
				DecisionType:        req.DecisionType,
				Decision:            req.Decision,
				ConditionExpression: req.ConditionExpression,
				ConditionJson:       gjson.New(string(conditionJSON)),
				Priority:            req.Priority,
				StopOnMatch:         req.StopOnMatch,
				Status:              req.Status,
				Remark:              req.Remark,
				CreatedBy:           userId,
			}).Insert()
			if err != nil {
				return err
			}
		}
		for _, action := range req.Actions {
			params, _ := json.Marshal(action.ActionParams)
			_, err := dao.SysRuleAction.Ctx(ctx).TX(tx).Data(do.SysRuleAction{
				Id:           utility.GenID(),
				TenantId:     tenantId,
				RuleId:       ruleId,
				ActionType:   action.ActionType,
				ActionParams: gjson.New(string(params)),
				Sort:         action.Sort,
				Status:       action.Status,
				CreatedBy:    userId,
			}).Insert()
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &v1.StrategyEditRes{Id: ruleId}, nil
}

func (s *sRule) validateStrategyEdit(ctx context.Context, req *v1.StrategyEditReq) error {
	if req.Scope == "" {
		req.Scope = "tenant"
	}
	if req.Scope != "tenant" && req.Scope != "platform" {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "策略作用域无效")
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
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "策略决策无效")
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
	for _, id := range ids {
		if err := checkCreatorDataScopeAccess(ctx, "sys_rule", "r", id); err != nil {
			return err
		}
		if _, err := dao.SysRule.Ctx(ctx).
			Where(do.SysRule{Id: id, TenantId: tenantId}).
			Data(do.SysRule{DeletedBy: userIdFromContext(ctx)}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.SysRule.Ctx(ctx).
			Where(do.SysRule{Id: id, TenantId: tenantId}).
			Delete(); err != nil {
			return err
		}
	}
	return nil
}

func (s *sRule) SetStatus(ctx context.Context, id int64, status int) error {
	if err := checkCreatorDataScopeAccess(ctx, "sys_rule", "r", id); err != nil {
		return err
	}
	_, err := dao.SysRule.Ctx(ctx).
		Where(do.SysRule{Id: id, TenantId: tenantIdFromContext(ctx)}).
		Data(do.SysRule{Status: status, UpdatedBy: userIdFromContext(ctx)}).
		Update()
	return err
}

func (s *sRule) Test(ctx context.Context, req *v1.StrategyTestReq) (*v1.StrategyTestRes, error) {
	tenantId := tenantIdFromContext(ctx)
	for _, action := range req.Actions {
		if _, ok, err := s.loadActionDefinition(ctx, tenantId, action.ActionType); err != nil {
			return nil, err
		} else if !ok {
			return &v1.StrategyTestRes{Matched: false, Error: "动作定义不存在或已停用: " + action.ActionType}, nil
		}
	}
	matched, err := evaluateRuleExpressionWithFields(req.ConditionExpression, req.Context, s.eventFields(ctx, req.EventType))
	if err != nil {
		return &v1.StrategyTestRes{Matched: false, Error: err.Error()}, nil
	}
	return &v1.StrategyTestRes{Matched: matched}, nil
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
		_, err := dao.SysDataIntegrationFieldTemplate.Ctx(ctx).
			Where(do.SysDataIntegrationFieldTemplate{Id: id, TenantId: tenantId}).
			Data(do.SysDataIntegrationFieldTemplate{
				Scope:     req.Scope,
				EventType: req.EventType,
				Title:     req.Title,
				Fields:    gjson.New(fieldsJSON),
				Examples:  gjson.New(examplesJSON),
				Status:    req.Status,
				Remark:    req.Remark,
				UpdatedBy: userIdFromContext(ctx),
			}).
			Update()
		return &v1.DataIntegrationFieldTemplateEditRes{Id: id}, err
	}
	id = utility.GenID()
	_, err := dao.SysDataIntegrationFieldTemplate.Ctx(ctx).Data(do.SysDataIntegrationFieldTemplate{
		Id:        id,
		TenantId:  tenantId,
		Scope:     req.Scope,
		EventType: req.EventType,
		Title:     req.Title,
		Fields:    gjson.New(fieldsJSON),
		Examples:  gjson.New(examplesJSON),
		Status:    req.Status,
		Remark:    req.Remark,
		CreatedBy: userIdFromContext(ctx),
	}).Insert()
	return &v1.DataIntegrationFieldTemplateEditRes{Id: id}, err
}

func (s *sRule) FieldTemplateDelete(ctx context.Context, ids []int64) error {
	return softDeleteRuleMetadata(ctx, "sys_data_integration_field_template", ids)
}

func (s *sRule) SetFieldTemplateStatus(ctx context.Context, id int64, status int) error {
	return setRuleMetadataStatus(ctx, "sys_data_integration_field_template", id, status)
}

func (s *sRule) ActionDefinitions(ctx context.Context, req *v1.StrategyActionListReq) (v1.StrategyActionListRes, error) {
	if req == nil {
		req = &v1.StrategyActionListReq{Status: -1}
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
		result := make(v1.StrategyActionListRes, len(ruleActionDefinitions))
		copy(result, ruleActionDefinitions)
		return result, nil
	}
	return items, nil
}

func (s *sRule) ActionDefinitionEdit(ctx context.Context, req *v1.StrategyActionEditReq) (*v1.StrategyActionEditRes, error) {
	if req.Scope == "" {
		req.Scope = "tenant"
	}
	if err := validateRuleScopeForCurrentTenant(ctx, req.Scope); err != nil {
		return nil, err
	}
	if !ruleActionExecutorAllowed(v1.StrategyActionDefinition{ExecutorType: req.ExecutorType}) {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "执行器类型不允许")
	}
	tenantId := tenantIdForRuleScope(ctx, req.Scope)
	paramJSON := encodeRuleAny(req.ParamSchema)
	configJSON := encodeRuleAny(req.ConfigSchema)
	id := req.Id
	if id > 0 {
		_, err := dao.SysRuleActionDefinition.Ctx(ctx).
			Where(do.SysRuleActionDefinition{Id: id, TenantId: tenantId}).
			Data(do.SysRuleActionDefinition{
				Scope:        req.Scope,
				ActionType:   req.ActionType,
				ExecutorType: req.ExecutorType,
				ActionGroup:  req.Group,
				Title:        req.Title,
				Description:  req.Description,
				AsyncOnly:    req.AsyncOnly,
				ParamSchema:  gjson.New(paramJSON),
				ConfigSchema: gjson.New(configJSON),
				Status:       req.Status,
				Remark:       req.Remark,
				UpdatedBy:    userIdFromContext(ctx),
			}).
			Update()
		return &v1.StrategyActionEditRes{Id: id}, err
	}
	id = utility.GenID()
	_, err := dao.SysRuleActionDefinition.Ctx(ctx).Data(do.SysRuleActionDefinition{
		Id:           id,
		TenantId:     tenantId,
		Scope:        req.Scope,
		ActionType:   req.ActionType,
		ExecutorType: req.ExecutorType,
		ActionGroup:  req.Group,
		Title:        req.Title,
		Description:  req.Description,
		AsyncOnly:    req.AsyncOnly,
		ParamSchema:  gjson.New(paramJSON),
		ConfigSchema: gjson.New(configJSON),
		Status:       req.Status,
		Remark:       req.Remark,
		CreatedBy:    userIdFromContext(ctx),
	}).Insert()
	return &v1.StrategyActionEditRes{Id: id}, err
}

func (s *sRule) ActionDefinitionDelete(ctx context.Context, ids []int64) error {
	return softDeleteRuleMetadata(ctx, "sys_rule_action_definition", ids)
}

func (s *sRule) SetActionDefinitionStatus(ctx context.Context, id int64, status int) error {
	return setRuleMetadataStatus(ctx, "sys_rule_action_definition", id, status)
}

func (s *sRule) LogList(ctx context.Context, req *v1.StrategyLogListReq) (*v1.StrategyLogListRes, error) {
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
	var items []v1.StrategyLogItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.StrategyLogItem{}
	}
	return &v1.StrategyLogListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) IngestLogList(ctx context.Context, req *v1.StrategyIngestLogListReq) (*v1.StrategyIngestLogListRes, error) {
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
	var items []v1.StrategyIngestLogItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.StrategyIngestLogItem{}
	}
	return &v1.StrategyIngestLogListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) OutputLogList(ctx context.Context, req *v1.StrategyOutputLogListReq) (*v1.StrategyOutputLogListRes, error) {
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
	var items []v1.StrategyOutputLogItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.StrategyOutputLogItem{}
	}
	return &v1.StrategyOutputLogListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) EventQueueList(ctx context.Context, req *v1.StrategyEventQueueListReq) (*v1.StrategyEventQueueListRes, error) {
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
	var items []v1.StrategyEventQueueItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.StrategyEventQueueItem{}
	}
	return &v1.StrategyEventQueueListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sRule) EventQueueRetry(ctx context.Context, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	for _, id := range ids {
		model := dao.SysRuleEventQueue.Ctx(ctx).
			Where(do.SysRuleEventQueue{Id: id, TenantId: tenantId, Status: "failed"})
		if _, err := model.Data(do.SysRuleEventQueue{
			Status:      "pending",
			RetryCount:  0,
			Error:       "",
			ScheduledAt: gtime.Now(),
		}).Update(); err != nil {
			return err
		}
		if _, err := model.Data("processed_at", nil).Update(); err != nil {
			return err
		}
	}
	return nil
}

func (s *sRule) RuntimeStats(ctx context.Context, req *v1.StrategyRuntimeStatsReq) (*v1.StrategyRuntimeStatsRes, error) {
	tenantId := tenantIdFromContext(ctx)
	res := &v1.StrategyRuntimeStatsRes{}
	if value, err := dao.SysRuleEventQueue.Ctx(ctx).
		Where(do.SysRuleEventQueue{TenantId: tenantId, Status: "pending"}).
		Count(); err != nil {
		return nil, err
	} else {
		res.PendingEvents = value
	}
	if value, err := dao.SysRuleEventQueue.Ctx(ctx).
		Where(do.SysRuleEventQueue{TenantId: tenantId, Status: "failed"}).
		Count(); err != nil {
		return nil, err
	} else {
		res.FailedEvents = value
	}
	if value, err := dao.SysDataIntegrationCleanLog.Ctx(ctx).
		Where(do.SysDataIntegrationCleanLog{TenantId: tenantId}).
		Where("created_at >= CURRENT_DATE").
		Count(); err != nil {
		return nil, err
	} else {
		res.TodayIngest = value
	}
	if value, err := dao.SysRuleOutputLog.Ctx(ctx).
		Where(do.SysRuleOutputLog{TenantId: tenantId, Status: "failed"}).
		Count(); err != nil {
		return nil, err
	} else {
		res.FailedOutputs = value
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
				g.Log().Warningf(ctx, "写入策略执行日志失败: %v", logErr)
			}
			return nil, evalErr
		}
		if !matched {
			if logErr := s.recordExecutionLog(ctx, input.TenantId, rule.Id, input.EventType, string(result.Decision), false, vars, result, nil, nil, time.Since(start)); logErr != nil {
				g.Log().Warningf(ctx, "写入策略执行日志失败: %v", logErr)
			}
			continue
		}
		result.Decision = RuleDecision(rule.Decision)
		result.Reason = rule.Name
		result.MatchedRuleIds = append(result.MatchedRuleIds, rule.Id)
		actions, actionErr := s.loadActions(ctx, rule.TenantId, rule.Id)
		if actionErr != nil {
			if logErr := s.recordExecutionLog(ctx, input.TenantId, rule.Id, input.EventType, string(result.Decision), true, vars, result, nil, actionErr, time.Since(start)); logErr != nil {
				g.Log().Warningf(ctx, "写入策略执行日志失败: %v", logErr)
			}
			return nil, actionErr
		}
		actionResult := s.executeStrategyActions(ctx, input.TenantId, actions, vars)
		result.Context["actions"] = actionResult
		if logErr := s.recordExecutionLog(ctx, input.TenantId, rule.Id, input.EventType, string(result.Decision), true, vars, result, actionResult, nil, time.Since(start)); logErr != nil {
			g.Log().Warningf(ctx, "写入策略执行日志失败: %v", logErr)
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
	_, err := dao.SysRuleEventQueue.Ctx(ctx).Data(do.SysRuleEventQueue{
		Id:          utility.GenID(),
		TenantId:    event.TenantId,
		EventType:   event.EventType,
		Payload:     gjson.New(encodeRuleAny(event.Payload)),
		Status:      "pending",
		ScheduledAt: gtime.Now(),
	}).Insert()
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

func (s *sRule) loadActions(ctx context.Context, tenantId string, ruleId int64) ([]v1.StrategyActionItem, error) {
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
	result := make([]v1.StrategyActionItem, 0, len(rows))
	for _, row := range rows {
		params := map[string]any{}
		_ = json.Unmarshal([]byte(row.ActionParams), &params)
		result = append(result, v1.StrategyActionItem{
			Id: row.Id, RuleId: row.RuleId, ActionType: row.ActionType, ActionParams: params, Sort: row.Sort, Status: row.Status,
		})
	}
	return result, nil
}

func (s *sRule) executeStrategyActions(ctx context.Context, tenantId string, actions []v1.StrategyActionItem, vars map[string]any) []map[string]any {
	result := make([]map[string]any, 0, len(actions))
	for _, action := range actions {
		item := map[string]any{"actionType": action.ActionType, "ok": true}
		if err := s.executeStrategyAction(ctx, tenantId, action, vars); err != nil {
			item["ok"] = false
			item["error"] = err.Error()
			result = append(result, item)
			continue
		}
		result = append(result, item)
	}
	return result
}

func (s *sRule) executeStrategyAction(ctx context.Context, tenantId string, action v1.StrategyActionItem, vars map[string]any) error {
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
		return s.writeRuleSystemLog(ctx, tenantId, "策略拒绝操作", fmt.Sprint(params["reason"]), params)
	case "risk.review":
		return s.writeRuleSecurityEvent(ctx, tenantId, "review_required", fmt.Sprint(params["reason"]), params)
	case "risk.challenge":
		return s.writeRuleSecurityEvent(ctx, tenantId, "challenge_required", fmt.Sprint(params["challengeType"]), params)
	case "risk.mark_risk", "security.raise_risk":
		return s.writeRuleSecurityEvent(ctx, tenantId, "risk_marked", fmt.Sprint(params["riskLevel"]), params)
	case "security.alert":
		sinkCode := strings.TrimSpace(fmt.Sprint(params["sinkCode"]))
		if sinkCode != "" {
			payload := copyRulePayload(vars)
			payload["message"] = fmt.Sprint(params["message"])
			payload["eventType"] = fmt.Sprint(params["eventType"])
			return s.sendDataIntegrationSink(ctx, tenantId, sinkCode, payload)
		}
		return s.writeRuleSystemLog(ctx, tenantId, "策略安全告警", fmt.Sprint(params["message"]), params)
	case "security.kick_session":
		userId := toInt64(params["userId"])
		if userId == 0 {
			return fmt.Errorf("踢出在线会话必须提供 userId")
		}
		return Online().RemoveSession(ctx, tenantId, userId)
	case "member.record_event":
		return s.writeRuleSystemLog(ctx, tenantId, "会员策略事件", fmt.Sprint(params["event"]), params)
	case "system.notice":
		title := strings.TrimSpace(fmt.Sprint(params["title"]))
		if title == "" {
			title = "策略引擎通知"
		}
		_, err := dao.AdminNotice.Ctx(ctx).Data(do.AdminNotice{
			Id:        utility.GenID(),
			TenantId:  tenantId,
			Title:     title,
			Content:   fmt.Sprint(params["content"]),
			Type:      1,
			Status:    1,
			Sort:      0,
			Remark:    "策略引擎自动创建",
			CreatedBy: userIdFromContext(ctx),
		}).Insert()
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
		sinkCode := strings.TrimSpace(fmt.Sprint(params["sinkCode"]))
		if sinkCode == "" {
			return fmt.Errorf("输出目标编码不能为空")
		}
		message := strings.TrimSpace(fmt.Sprint(params["message"]))
		if message == "" {
			message = fmt.Sprintf("策略告警: %s", fmt.Sprint(params["eventType"]))
		}
		payload := copyRulePayload(vars)
		if extra, ok := params["payload"].(map[string]any); ok {
			for key, value := range extra {
				payload[key] = value
			}
		}
		payload["message"] = message
		return s.sendDataIntegrationSink(ctx, tenantId, sinkCode, payload)
	case "security.block_ip":
		ip := strings.TrimSpace(fmt.Sprint(params["ip"]))
		if ip == "" {
			ip = strings.TrimSpace(fmt.Sprint(params["sourceIp"]))
		}
		if ip == "" {
			return fmt.Errorf("封禁 IP 不能为空")
		}
		expiresMinutes := toInt64(params["expiresMinutes"])
		if expiresMinutes <= 0 {
			expiresMinutes = int64(Config().RuntimeInt(ctx, "security.ipBlock.defaultMinutes", "", 60))
		}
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
		expiresMinutes := toInt64(params["expiresMinutes"])
		if expiresMinutes <= 0 {
			expiresMinutes = int64(Config().RuntimeInt(ctx, "security.ipBlock.defaultMinutes", "", 60))
		}
		var expiresAt *gtime.Time
		if expiresMinutes > 0 {
			expiresAt = gtime.Now().Add(time.Duration(expiresMinutes) * time.Minute)
		}
		_, err := dao.SysSecurityAccountLock.Ctx(ctx).Data(do.SysSecurityAccountLock{
			Id:        utility.GenID(),
			TenantId:  tenantId,
			Username:  username,
			UserId:    userId,
			Reason:    fmt.Sprint(params["reason"]),
			ExpiresAt: expiresAt,
			Status:    1,
			CreatedBy: userIdFromContext(ctx),
		}).Insert()
		return err
	case "security.force_password_change":
		userId := toInt64(params["userId"])
		username := strings.TrimSpace(fmt.Sprint(params["username"]))
		if userId > 0 {
			_, err := dao.AdminUser.Ctx(ctx).
				Where(do.AdminUser{Id: userId, TenantId: tenantId}).
				Data(do.AdminUser{MustChangePassword: true}).
				Update()
			return err
		}
		if username == "" {
			return fmt.Errorf("强制改密必须提供 username 或 userId")
		}
		_, err := dao.AdminUser.Ctx(ctx).
			Where(do.AdminUser{Username: username, TenantId: tenantId}).
			Data(do.AdminUser{MustChangePassword: true}).
			Update()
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
		_, err := dao.SysLog.Ctx(ctx).Data(do.SysLog{
			Id:           utility.GenID(),
			TenantId:     tenantId,
			Title:        fmt.Sprint(params["title"]),
			Method:       "RULE",
			Url:          fmt.Sprint(params["path"]),
			Ip:           fmt.Sprint(params["sourceIp"]),
			UserAgent:    fmt.Sprint(params["userAgent"]),
			RequestBody:  fmt.Sprint(params["content"]),
			ResponseBody: "",
			Status:       1,
			Duration:     0,
			UserId:       toInt64(params["userId"]),
			Username:     fmt.Sprint(params["username"]),
		}).Insert()
		return err
	case "member.add_points", "member.deduct_points":
		return s.executeMemberPointsAction(ctx, tenantId, executorType, params)
	case "member.adjust_level":
		_, err := dao.TenantMember.Ctx(ctx).
			Where(do.TenantMember{Id: toInt64(params["memberId"]), TenantId: tenantId}).
			Data(do.TenantMember{LevelId: toInt64(params["levelId"])}).
			Update()
		return err
	case "member.disable":
		_, err := dao.TenantMember.Ctx(ctx).
			Where(do.TenantMember{Id: toInt64(params["memberId"]), TenantId: tenantId}).
			Data(do.TenantMember{Status: 0, Remark: fmt.Sprint(params["reason"])}).
			Update()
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
	return encodeRuleAnyWithFallback(value, "{}")
}

func encodeRuleAnyWithFallback(value any, fallback string) string {
	if value == nil {
		return fallback
	}
	raw, err := json.Marshal(value)
	if err != nil || len(raw) == 0 || string(raw) == "null" {
		return fallback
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
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "只有平台租户可以维护平台策略元数据")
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
	for _, id := range ids {
		switch table {
		case "sys_data_integration_field_template":
			if _, err := dao.SysDataIntegrationFieldTemplate.Ctx(ctx).
				Where(do.SysDataIntegrationFieldTemplate{Id: id, TenantId: tenantId}).
				Data(do.SysDataIntegrationFieldTemplate{DeletedBy: userIdFromContext(ctx)}).
				Update(); err != nil {
				return err
			}
			if _, err := dao.SysDataIntegrationFieldTemplate.Ctx(ctx).
				Where(do.SysDataIntegrationFieldTemplate{Id: id, TenantId: tenantId}).
				Delete(); err != nil {
				return err
			}
		case "sys_rule_action_definition":
			if _, err := dao.SysRuleActionDefinition.Ctx(ctx).
				Where(do.SysRuleActionDefinition{Id: id, TenantId: tenantId}).
				Data(do.SysRuleActionDefinition{DeletedBy: userIdFromContext(ctx)}).
				Update(); err != nil {
				return err
			}
			if _, err := dao.SysRuleActionDefinition.Ctx(ctx).
				Where(do.SysRuleActionDefinition{Id: id, TenantId: tenantId}).
				Delete(); err != nil {
				return err
			}
		default:
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "不支持的策略元数据表")
		}
	}
	return nil
}

func setRuleMetadataStatus(ctx context.Context, table string, id int64, status int) error {
	tenantId := tenantIdFromContext(ctx)
	switch table {
	case "sys_data_integration_field_template":
		_, err := dao.SysDataIntegrationFieldTemplate.Ctx(ctx).
			Where(do.SysDataIntegrationFieldTemplate{Id: id, TenantId: tenantId}).
			Data(do.SysDataIntegrationFieldTemplate{Status: status, UpdatedBy: userIdFromContext(ctx)}).
			Update()
		return err
	case "sys_rule_action_definition":
		_, err := dao.SysRuleActionDefinition.Ctx(ctx).
			Where(do.SysRuleActionDefinition{Id: id, TenantId: tenantId}).
			Data(do.SysRuleActionDefinition{Status: status, UpdatedBy: userIdFromContext(ctx)}).
			Update()
		return err
	default:
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "不支持的策略元数据表")
	}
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

func validateDataIntegrationSinkConfig(sinkType string, config map[string]any) error {
	switch sinkType {
	case "http":
		if ruleConfigString(config, "url") == "" && ruleConfigString(config, "baseUrl") == "" {
			return fmt.Errorf("HTTP 输出目标需要配置 url 或 baseUrl")
		}
	case "feishu", "lark":
		if ruleConfigString(config, "webhook") == "" {
			return fmt.Errorf("飞书输出目标需要配置 webhook")
		}
	case "kafka":
		if !ruleConfigHasStringOrList(config, "brokers") {
			return fmt.Errorf("Kafka 输出目标需要配置 brokers")
		}
		if _, err := buildRuleKafkaConfig(config); err != nil {
			return err
		}
	case "s3":
		if ruleConfigString(config, "endpoint") == "" {
			return fmt.Errorf("S3 输出目标需要配置 endpoint")
		}
		if strings.EqualFold(ruleConfigString(config, "credentialMode"), "static") && !ruleS3ConfigHasStaticCredentials(config) {
			return fmt.Errorf("S3 静态凭证需要配置 accessKey、secretKey")
		}
	case "elasticsearch", "opensearch":
		if ruleConfigString(config, "baseUrl") == "" && ruleConfigString(config, "url") == "" {
			return fmt.Errorf("%s 输出目标需要配置 baseUrl", strings.ToUpper(sinkType))
		}
	case "splunk":
		if ruleConfigString(config, "hecUrl") == "" && ruleConfigString(config, "url") == "" {
			return fmt.Errorf("Splunk 输出目标需要配置 HEC URL")
		}
		if ruleConfigString(config, "token") == "" {
			return fmt.Errorf("Splunk 输出目标需要配置 HEC token")
		}
	case "log":
		return nil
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

func (s *sRule) sendDataIntegrationSink(ctx context.Context, tenantId, sinkCode string, payload map[string]any) error {
	return s.sendDataIntegrationSinkWithConfig(ctx, tenantId, sinkCode, payload, nil)
}

func (s *sRule) sendDataIntegrationSinkWithConfig(ctx context.Context, tenantId, sinkCode string, payload map[string]any, overrideConfig map[string]any) error {
	var sink struct {
		Id       int64  `json:"id"`
		Code     string `json:"code"`
		SinkType string `json:"sink_type"`
		Config   string `json:"config"`
	}
	if err := dao.SysDataIntegrationSink.Ctx(ctx).
		Fields("id, code, sink_type, config::text AS config").
		Where(do.SysDataIntegrationSink{TenantId: tenantId, Code: sinkCode, Status: 1}).
		Limit(1).
		Scan(&sink); err != nil {
		return err
	}
	if sink.Id == 0 {
		return fmt.Errorf("输出目标不存在或已停用: %s", sinkCode)
	}
	config, err := decryptRuleEndpointConfig(parseRuleConfig(sink.Config), ruleConfigAesKey(ctx))
	if err != nil {
		return err
	}
	config = mergeRuleConnectorConfig(config, overrideConfig)
	status := "success"
	errorText := ""
	if err := sendOutputPayload(ctx, sink.SinkType, config, payload); err != nil {
		status = "failed"
		errorText = err.Error()
	}
	payloadJSON := encodeRuleConfig(payload)
	if _, err := dao.SysRuleOutputLog.Ctx(ctx).Data(do.SysRuleOutputLog{
		Id:        utility.GenID(),
		TenantId:  tenantId,
		SinkId:    sink.Id,
		SinkCode:  sink.Code,
		SinkType:  sink.SinkType,
		EventType: fmt.Sprint(payload["eventType"]),
		Payload:   gjson.New(payloadJSON),
		Status:    status,
		Error:     errorText,
	}).Insert(); err != nil {
		return err
	}
	if errorText != "" {
		return fmt.Errorf("%s", errorText)
	}
	return nil
}

func sendOutputPayload(ctx context.Context, sinkType string, config map[string]any, payload map[string]any) error {
	if err := validateDataIntegrationSinkConfig(sinkType, config); err != nil {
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
		return fmt.Errorf("输出目标类型无效")
	}
}

func sendHTTPOutput(ctx context.Context, config map[string]any, payload map[string]any) error {
	url := resolveHTTPOutputURL(config)
	if !strings.HasPrefix(strings.ToLower(url), "https://") && !ruleConfigBool(config, "allowInsecure") {
		return fmt.Errorf("HTTP 输出目标默认只允许 HTTPS，开发环境可显式配置 allowInsecure")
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

func sendFeishuOutput(ctx context.Context, config map[string]any, payload map[string]any) error {
	webhook := ruleConfigString(config, "webhook")
	message := ruleConfigString(payload, "message")
	if message == "" {
		message = "Vogo 策略引擎告警"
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
		return fmt.Errorf("输出目标 HTTP 状态码异常: %d %s", resp.StatusCode, string(body))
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
		result, err := tx.ExecContext(ctx, ruleMemberPointsUpdateSQL(), points, memberId, tenantId)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return fmt.Errorf("会员不存在")
		}
		value, err := tx.Ctx(ctx).Raw(memberPointsSelectSQL(), memberId, tenantId).Value()
		if err != nil {
			return err
		}
		balance = value.Int64()
		_, err = dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Data(do.TenantMemberPointsLog{
			Id:         utility.GenID(),
			TenantId:   tenantId,
			MemberId:   memberId,
			ChangeType: "rule",
			Points:     points,
			Balance:    balance,
			Reason:     fmt.Sprint(params["reason"]),
			CreatedBy:  userIdFromContext(ctx),
		}).Insert()
		return err
	})
	return err
}

func ruleMemberPointsUpdateSQL() string {
	return `UPDATE tenant_member
	   SET points = points + $1,
	       updated_at = NOW()
	 WHERE id = $2
	   AND tenant_id = $3
	   AND deleted_at IS NULL`
}

func (s *sRule) writeRuleSystemLog(ctx context.Context, tenantId, title, content string, params map[string]any) error {
	_, err := dao.SysLog.Ctx(ctx).Data(do.SysLog{
		Id:           utility.GenID(),
		TenantId:     tenantId,
		Title:        title,
		Method:       "RULE",
		Url:          fmt.Sprint(params["path"]),
		Ip:           fmt.Sprint(params["sourceIp"]),
		UserAgent:    fmt.Sprint(params["userAgent"]),
		RequestBody:  content,
		ResponseBody: "",
		Status:       1,
		Duration:     0,
		UserId:       toInt64(params["userId"]),
		Username:     fmt.Sprint(params["username"]),
	}).Insert()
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
	errText := ""
	if evalErr != nil {
		errText = evalErr.Error()
	}
	_, err := dao.SysRuleExecutionLog.Ctx(ctx).Data(do.SysRuleExecutionLog{
		Id:           utility.GenID(),
		TenantId:     tenantId,
		RuleId:       ruleId,
		EventType:    eventType,
		Decision:     decision,
		Matched:      matched,
		Input:        gjson.New(encodeRuleAny(input)),
		Output:       gjson.New(encodeRuleAny(output)),
		ActionResult: gjson.New(encodeRuleAnyWithFallback(actionResult, "[]")),
		Error:        errText,
		Duration:     int(duration.Milliseconds()),
	}).Insert()
	return err
}
