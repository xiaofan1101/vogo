package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"

	v1 "vogo/api/admin/v1"
	"vogo/utility"
)

type SecuritySignal struct {
	TenantId    string
	SignalType  string
	SourceIp    string
	Username    string
	UserId      int64
	Path        string
	Method      string
	UserAgent   string
	RequestBody string
	StatusCode  int
	ErrorCode   int
	RiskScore   int64
}

type SecurityEventRecord struct {
	TenantId      string
	EventType     string
	AttackType    string
	RiskLevel     string
	RiskScore     int64
	SourceIp      string
	Username      string
	UserId        int64
	Path          string
	Method        string
	UserAgent     string
	Evidence      map[string]any
	MatchedRuleId int64
}

type sSecurity struct{}

var securityService = &sSecurity{}

func Security() *sSecurity {
	return securityService
}

func classifySecuritySignal(signal SecuritySignal) (SecurityEventRecord, bool) {
	text := strings.ToLower(signal.Path + "\n" + signal.RequestBody + "\n" + signal.UserAgent)
	event := SecurityEventRecord{
		TenantId:  signal.TenantId,
		EventType: signal.SignalType,
		SourceIp:  signal.SourceIp,
		Username:  signal.Username,
		UserId:    signal.UserId,
		Path:      signal.Path,
		Method:    signal.Method,
		UserAgent: signal.UserAgent,
		Evidence: map[string]any{
			"path":       signal.Path,
			"method":     signal.Method,
			"statusCode": signal.StatusCode,
			"errorCode":  signal.ErrorCode,
		},
	}

	switch {
	case containsSecurityNeedle(text, " union select ", "' or 1=1", "\" or \"1\"=\"1", "information_schema", "pg_sleep(", " sleep(", "--"):
		event.AttackType = "sql_injection_probe"
		event.RiskLevel = "high"
		event.RiskScore = maxInt64(signal.RiskScore, 90)
	case containsSecurityNeedle(text, "<script", "javascript:", "onerror=", "onload="):
		event.AttackType = "xss_probe"
		event.RiskLevel = "medium"
		event.RiskScore = maxInt64(signal.RiskScore, 65)
	case containsSecurityNeedle(text, "../", "..%2f", "%2e%2e", "/etc/passwd", "\\..\\"):
		event.AttackType = "path_traversal_probe"
		event.RiskLevel = "high"
		event.RiskScore = maxInt64(signal.RiskScore, 85)
	case containsSecurityNeedle(text, "169.254.169.254", "file://", "gopher://", "dict://"):
		event.AttackType = "ssrf_probe"
		event.RiskLevel = "high"
		event.RiskScore = maxInt64(signal.RiskScore, 85)
	case signal.SignalType == "permission.denied" || signal.ErrorCode == 10003:
		event.AttackType = "access_control_probe"
		event.RiskLevel = "medium"
		event.RiskScore = maxInt64(signal.RiskScore, 60)
	case signal.SignalType == "auth.login.failed":
		event.AttackType = "brute_force_probe"
		event.RiskLevel = "low"
		event.RiskScore = maxInt64(signal.RiskScore, 30)
	default:
		return SecurityEventRecord{}, false
	}
	if event.EventType == "" {
		event.EventType = "security.signal"
	}
	return event, true
}

func containsSecurityNeedle(text string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func buildSecurityDenyDecision(ip, reason string) *RuleDecisionResult {
	return &RuleDecisionResult{
		Decision: RuleDecisionDeny,
		Reason:   reason,
		Context:  map[string]any{"ip": ip},
	}
}

func buildSecurityRuleInput(signal SecuritySignal) (RuleInput, bool) {
	event, classified := classifySecuritySignal(signal)
	context := map[string]any{
		"tenantId":    signal.TenantId,
		"eventType":   signal.SignalType,
		"path":        signal.Path,
		"method":      signal.Method,
		"ip":          signal.SourceIp,
		"sourceIp":    signal.SourceIp,
		"userAgent":   signal.UserAgent,
		"username":    signal.Username,
		"userId":      signal.UserId,
		"statusCode":  signal.StatusCode,
		"errorCode":   signal.ErrorCode,
		"requestBody": signal.RequestBody,
	}
	riskScore := signal.RiskScore
	if classified {
		context["attackType"] = event.AttackType
		context["riskLevel"] = event.RiskLevel
		context["riskScore"] = event.RiskScore
		riskScore = event.RiskScore
	} else {
		context["riskScore"] = riskScore
	}
	eventType := signal.SignalType
	if eventType == "" {
		eventType = "security.request"
	}
	return RuleInput{
		TenantId:  signal.TenantId,
		EventType: eventType,
		Path:      signal.Path,
		Method:    signal.Method,
		IP:        signal.SourceIp,
		UserAgent: signal.UserAgent,
		Username:  signal.Username,
		UserId:    signal.UserId,
		RiskScore: riskScore,
		Context:   context,
	}, classified
}

func (s *sSecurity) CollectSignal(ctx context.Context, signal SecuritySignal) error {
	if signal.TenantId == "" {
		signal.TenantId = tenantIdFromContext(ctx)
	}
	event, ok := classifySecuritySignal(signal)
	if !ok {
		return nil
	}
	input, _ := buildSecurityRuleInput(signal)
	if count, countErr := s.securitySignalWindowCount(ctx, signal, 5); countErr == nil {
		input.Context["count"] = count + 1
	}
	if decision, err := Rule().Decide(ctx, input); err != nil {
		g.Log().Warningf(ctx, "安全信号策略执行失败: %v", err)
	} else if len(decision.MatchedRuleIds) > 0 {
		event.MatchedRuleId = decision.MatchedRuleIds[0]
	}
	return s.writeEvent(ctx, event)
}

func (s *sSecurity) CheckRequest(ctx context.Context, signal SecuritySignal) (*RuleDecisionResult, error) {
	if signal.TenantId == "" {
		signal.TenantId = tenantIdFromContext(ctx)
	}
	var (
		blocked bool
		reason  string
	)
	err := Tenant().WithTenantContext(gctx.New(), signal.TenantId, func(ctx context.Context) error {
		var err error
		blocked, reason, err = s.IsIpBlocked(ctx, signal.TenantId, signal.SourceIp)
		return err
	})
	if err != nil {
		return nil, err
	}
	if blocked {
		return buildSecurityDenyDecision(signal.SourceIp, reason), nil
	}
	if rateLimited, _, rateErr := s.checkRequestRateLimit(ctx, signal); rateErr != nil {
		g.Log().Warningf(ctx, "安全限流检查失败: %v", rateErr)
	} else if rateLimited {
		return buildSecurityDenyDecision(signal.SourceIp, "请求过于频繁，请稍后再试"), nil
	}
	input, classified := buildSecurityRuleInput(signal)
	if count, countErr := s.securitySignalWindowCount(ctx, signal, 5); countErr == nil {
		input.Context["count"] = count + 1
	} else {
		g.Log().Warningf(ctx, "安全检测窗口计数失败: %v", countErr)
	}
	decision, ruleErr := Rule().Decide(ctx, input)
	if ruleErr != nil {
		return nil, ruleErr
	}
	event, ok := classifySecuritySignal(signal)
	if ok {
		if len(decision.MatchedRuleIds) > 0 {
			event.MatchedRuleId = decision.MatchedRuleIds[0]
		}
		s.writeEventAsync(event)
		if decision.Decision != RuleDecisionAllow {
			return decision, nil
		}
		if classified && event.RiskLevel == "high" && Config().RuntimeBool(ctx, "security.request.blockHighRisk", "", true) {
			return buildSecurityDenyDecision(signal.SourceIp, "高风险攻击探测已阻断"), nil
		}
	}
	return decision, nil
}

func (s *sSecurity) checkRequestRateLimit(ctx context.Context, signal SecuritySignal) (bool, int64, error) {
	limit := Config().RuntimeInt(ctx, "security.rateLimit.perMinute", "", 600)
	if limit <= 0 || signal.SourceIp == "" {
		return false, 0, nil
	}
	key := fmt.Sprintf("security:rate:%s:%s:%s", signal.TenantId, signal.SourceIp, time.Now().Format("200601021504"))
	value, err := g.Redis().Do(ctx, "INCR", key)
	if err != nil {
		return false, 0, err
	}
	count := value.Int64()
	if count == 1 {
		_, _ = g.Redis().Expire(ctx, key, 70)
	}
	return count > int64(limit), count, nil
}

func (s *sSecurity) writeEvent(ctx context.Context, event SecurityEventRecord) error {
	if event.TenantId == "" {
		event.TenantId = tenantIdFromContext(ctx)
	}
	evidence, _ := json.Marshal(event.Evidence)
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO sys_security_event
		    (id, tenant_id, event_type, attack_type, risk_level, risk_score, source_ip, username,
		     user_id, path, method, user_agent, evidence, status, matched_rule_id, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,CAST($13 AS jsonb),'open',$14,NOW())`,
		utility.GenID(), event.TenantId, event.EventType, event.AttackType, event.RiskLevel, event.RiskScore,
		event.SourceIp, event.Username, event.UserId, event.Path, event.Method, event.UserAgent, string(evidence), event.MatchedRuleId,
	)
	return err
}

func (s *sSecurity) writeEventAsync(event SecurityEventRecord) {
	if event.TenantId == "" {
		event.TenantId = "default"
	}
	go func(event SecurityEventRecord) {
		ctx := gctx.New()
		if err := Tenant().WithTenantContext(ctx, event.TenantId, func(ctx context.Context) error {
			return s.writeEvent(ctx, event)
		}); err != nil {
			g.Log().Warningf(ctx, "写入安全事件失败: %v", err)
		}
	}(event)
}

func activeIpBlockQuery() string {
	return `
		SELECT id, reason
		  FROM sys_security_ip_block
		 WHERE tenant_id=$1 AND ip=$2 AND status=1 AND deleted_at IS NULL
		   AND (expires_at IS NULL OR expires_at > NOW())`
}

func activeAccountLockQuery() string {
	return `
		SELECT id, reason
		  FROM sys_security_account_lock
		 WHERE tenant_id=$1 AND status=1 AND deleted_at IS NULL
		   AND (expires_at IS NULL OR expires_at > NOW())
		   AND (($2 <> '' AND username=$3) OR ($4 > 0 AND user_id=$5))`
}

func securitySignalWindowCountQuery() string {
	return `
		SELECT COUNT(*)
		  FROM sys_security_event
		 WHERE tenant_id=$1
		   AND created_at >= NOW() - (CAST($2 AS text) || ' minutes')::interval
		   AND (($3 <> '' AND source_ip=$4) OR ($5 <> '' AND username=$6))
		   AND ($7 = '' OR event_type=$8 OR attack_type=$9)`
}

func normalizeSecurityLookupError(err error) error {
	if err == nil || isNoRowsError(err) {
		return nil
	}
	return err
}

func (s *sSecurity) IsIpBlocked(ctx context.Context, tenantId, ip string) (bool, string, error) {
	if ip == "" {
		return false, "", nil
	}
	var row struct {
		Id     int64  `json:"id"`
		Reason string `json:"reason"`
	}
	err := g.DB().Ctx(ctx).Raw(activeIpBlockQuery(), tenantId, ip).Scan(&row)
	if err = normalizeSecurityLookupError(err); err != nil {
		return false, "", err
	}
	return row.Id > 0, row.Reason, nil
}

func (s *sSecurity) IsAccountLocked(ctx context.Context, tenantId, username string, userId int64) (bool, string, error) {
	username = strings.TrimSpace(username)
	if username == "" && userId == 0 {
		return false, "", nil
	}
	var row struct {
		Id     int64  `json:"id"`
		Reason string `json:"reason"`
	}
	err := g.DB().Ctx(ctx).Raw(activeAccountLockQuery(), tenantId, username, username, userId, userId).Scan(&row)
	if err = normalizeSecurityLookupError(err); err != nil {
		return false, "", err
	}
	return row.Id > 0, row.Reason, nil
}

func (s *sSecurity) RecordLoginFailure(ctx context.Context, tenantId, username string, userId int64) error {
	maxAttempts := Config().RuntimeIntForTenant(ctx, tenantId, "security.login.maxFailedAttempts", "", 5)
	if maxAttempts <= 0 {
		return nil
	}
	lockMinutes := Config().RuntimeIntForTenant(ctx, tenantId, "security.login.lockMinutes", "", 30)
	if lockMinutes <= 0 {
		lockMinutes = 30
	}
	value, err := g.DB().Ctx(ctx).Raw(`
		SELECT COUNT(*)
		  FROM sys_login_log
		 WHERE tenant_id=$1
		   AND username=$2
		   AND status=2
		   AND login_time >= NOW() - (CAST($3 AS text) || ' minutes')::interval`,
		tenantId, username, lockMinutes,
	).Value()
	if err != nil {
		return err
	}
	if value.Int()+1 < maxAttempts {
		return nil
	}
	_, err = g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO sys_security_account_lock (id, tenant_id, username, user_id, reason, expires_at, status, created_at)
		VALUES ($1,$2,$3,$4,$5,NOW() + (CAST($6 AS text) || ' minutes')::interval,1,NOW())`,
		utility.GenID(), tenantId, username, userId, "登录失败次数过多", lockMinutes,
	)
	return err
}

func (s *sSecurity) securitySignalWindowCount(ctx context.Context, signal SecuritySignal, minutes int) (int64, error) {
	if minutes <= 0 {
		minutes = 5
	}
	value, err := g.DB().Ctx(ctx).Raw(
		securitySignalWindowCountQuery(),
		signal.TenantId,
		minutes,
		signal.SourceIp,
		signal.SourceIp,
		signal.Username,
		signal.Username,
		signal.SignalType,
		signal.SignalType,
		signal.SignalType,
	).Value()
	if err != nil {
		return 0, err
	}
	return value.Int64(), nil
}

func (s *sSecurity) EventList(ctx context.Context, req *v1.SecurityEventListReq) (*v1.SecurityEventListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "tenant_id = $1"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.AttackType != "" {
		where += fmt.Sprintf(" AND attack_type = $%d", argIdx)
		args = append(args, req.AttackType)
		argIdx++
	}
	if req.RiskLevel != "" {
		where += fmt.Sprintf(" AND risk_level = $%d", argIdx)
		args = append(args, req.RiskLevel)
		argIdx++
	}
	if req.Status != "" {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	if req.SourceIp != "" {
		where += fmt.Sprintf(" AND source_ip ILIKE $%d", argIdx)
		args = append(args, "%"+strings.TrimSpace(req.SourceIp)+"%")
		argIdx++
	}
	if req.Username != "" {
		where += fmt.Sprintf(" AND username ILIKE $%d", argIdx)
		args = append(args, "%"+strings.TrimSpace(req.Username)+"%")
		argIdx++
	}
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_security_event WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT id, event_type, attack_type, risk_level, risk_score, source_ip, username,
		       COALESCE(user_id, 0) AS user_id, path, method, user_agent, evidence::text AS evidence,
		       status, COALESCE(matched_rule_id, 0) AS matched_rule_id,
		       COALESCE(handled_by, 0) AS handled_by, handled_remark, created_at, handled_at
		  FROM sys_security_event
		 WHERE %s
		 ORDER BY created_at DESC, id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var items []v1.SecurityEventItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.SecurityEventItem{}
	}
	return &v1.SecurityEventListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sSecurity) SetEventStatus(ctx context.Context, req *v1.SecurityEventStatusReq) error {
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE sys_security_event
		    SET status=$1, handled_by=$2, handled_remark=$3, handled_at=NOW()
		  WHERE id=$4 AND tenant_id=$5`,
		req.Status, userIdFromContext(ctx), req.Remark, req.Id, tenantIdFromContext(ctx),
	)
	return err
}

func (s *sSecurity) BlockIpList(ctx context.Context, req *v1.SecurityBlockIpListReq) (*v1.SecurityBlockIpListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "tenant_id = $1 AND deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.Ip != "" {
		where += fmt.Sprintf(" AND ip ILIKE $%d", argIdx)
		args = append(args, "%"+strings.TrimSpace(req.Ip)+"%")
		argIdx++
	}
	if req.Status >= 0 {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_security_ip_block WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT id, ip, reason, source, expires_at, status, created_at
		  FROM sys_security_ip_block
		 WHERE %s
		 ORDER BY created_at DESC, id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var items []v1.SecurityBlockIpItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.SecurityBlockIpItem{}
	}
	return &v1.SecurityBlockIpListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sSecurity) BlockIpEdit(ctx context.Context, req *v1.SecurityBlockIpEditReq) (*v1.SecurityBlockIpEditRes, error) {
	tenantId := tenantIdFromContext(ctx)
	id := req.Id
	if id > 0 {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE sys_security_ip_block
			    SET ip=$1, reason=$2, source=$3, expires_at=NULLIF($4, '')::timestamptz,
			        status=$5, updated_by=$6, updated_at=NOW()
			  WHERE id=$7 AND tenant_id=$8 AND deleted_at IS NULL`,
			req.Ip, req.Reason, req.Source, req.ExpiresAt, req.Status, userIdFromContext(ctx), id, tenantId,
		)
		return &v1.SecurityBlockIpEditRes{Id: id}, err
	}
	id = utility.GenID()
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO sys_security_ip_block
		    (id, tenant_id, ip, reason, source, expires_at, status, created_by, created_at)
		 VALUES ($1,$2,$3,$4,$5,NULLIF($6, '')::timestamptz,$7,$8,NOW())`,
		id, tenantId, req.Ip, req.Reason, req.Source, req.ExpiresAt, req.Status, userIdFromContext(ctx),
	)
	return &v1.SecurityBlockIpEditRes{Id: id}, err
}

func (s *sSecurity) BlockIpDelete(ctx context.Context, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	for _, id := range ids {
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE sys_security_ip_block SET deleted_by=$1, deleted_at=NOW() WHERE id=$2 AND tenant_id=$3 AND deleted_at IS NULL`,
			userIdFromContext(ctx), id, tenantId,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *sSecurity) AccountUnlock(ctx context.Context, req *v1.SecurityAccountUnlockReq) error {
	tenantId := tenantIdFromContext(ctx)
	where := "tenant_id=$1 AND status=1 AND deleted_at IS NULL"
	args := []interface{}{tenantId}
	if req.UserId > 0 {
		where += " AND user_id=$2"
		args = append(args, req.UserId)
	} else {
		where += " AND username=$2"
		args = append(args, req.Username)
	}
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		"UPDATE sys_security_account_lock SET status=0, updated_by=$3, updated_at=NOW() WHERE "+where,
		append(args, userIdFromContext(ctx))...,
	)
	return err
}

func (s *sSecurity) Stats(ctx context.Context, req *v1.SecurityStatsReq) (*v1.SecurityStatsRes, error) {
	tenantId := tenantIdFromContext(ctx)
	res := &v1.SecurityStatsRes{}
	openVal, err := g.DB().Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_security_event WHERE tenant_id=$1 AND status='open'`, tenantId).Value()
	if err != nil {
		return nil, err
	}
	highVal, err := g.DB().Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_security_event WHERE tenant_id=$1 AND risk_level='high' AND created_at >= NOW() - ($2 || ' days')::interval`, tenantId, req.Days).Value()
	if err != nil {
		return nil, err
	}
	blockVal, err := g.DB().Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_security_ip_block WHERE tenant_id=$1 AND status=1 AND deleted_at IS NULL AND (expires_at IS NULL OR expires_at > NOW())`, tenantId).Value()
	if err != nil {
		return nil, err
	}
	lockVal, err := g.DB().Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_security_account_lock WHERE tenant_id=$1 AND status=1 AND deleted_at IS NULL AND (expires_at IS NULL OR expires_at > NOW())`, tenantId).Value()
	if err != nil {
		return nil, err
	}
	res.OpenEvents = openVal.Int()
	res.HighRiskEvents = highVal.Int()
	res.BlockedIps = blockVal.Int()
	res.LockedAccounts = lockVal.Int()
	var trend []v1.SecurityTrendItem
	err = g.DB().Ctx(ctx).Raw(`
		SELECT TO_CHAR(created_at::date, 'YYYY-MM-DD') AS date, attack_type, COUNT(*)::int AS count
		  FROM sys_security_event
		 WHERE tenant_id=$1 AND created_at >= NOW() - ($2 || ' days')::interval
		 GROUP BY created_at::date, attack_type
		 ORDER BY date ASC, attack_type ASC`, tenantId, req.Days).Scan(&trend)
	if err != nil {
		return nil, err
	}
	if trend == nil {
		trend = []v1.SecurityTrendItem{}
	}
	res.AttackTrend = trend
	return res, nil
}

func (s *sSecurity) RecordPermissionDenied(ctx context.Context, path, method string) {
	if r := g.RequestFromCtx(ctx); r != nil {
		_ = s.CollectSignal(ctx, SecuritySignal{
			TenantId:   tenantIdFromContext(ctx),
			SignalType: "permission.denied",
			SourceIp:   r.GetClientIp(),
			Username:   fmt.Sprint(r.GetCtxVar("username")),
			UserId:     userIdFromContext(ctx),
			Path:       path,
			Method:     method,
			UserAgent:  r.UserAgent(),
			ErrorCode:  10003,
		})
	}
}

func (s *sSecurity) RecordLoginSignal(ctx context.Context, tenantId, username string, success bool, msg string) {
	signalType := "auth.login.success"
	if !success {
		signalType = "auth.login.failed"
	}
	signal := SecuritySignal{TenantId: tenantId, SignalType: signalType, Username: username}
	if r := g.RequestFromCtx(ctx); r != nil {
		signal.SourceIp = r.GetClientIp()
		signal.UserAgent = r.UserAgent()
		signal.Path = r.URL.Path
		signal.Method = r.Method
	}
	_ = s.CollectSignal(ctx, signal)
}
