package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/gtime"

	v1 "vogo/api/admin/strategy"
	"vogo/internal/dao"
	"vogo/internal/model/do"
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
	_, err := dao.SysSecurityEvent.Ctx(ctx).Data(do.SysSecurityEvent{
		Id:            utility.GenID(),
		TenantId:      event.TenantId,
		EventType:     event.EventType,
		AttackType:    event.AttackType,
		RiskLevel:     event.RiskLevel,
		RiskScore:     event.RiskScore,
		SourceIp:      event.SourceIp,
		Username:      event.Username,
		UserId:        event.UserId,
		Path:          event.Path,
		Method:        event.Method,
		UserAgent:     event.UserAgent,
		Evidence:      gjson.New(event.Evidence),
		Status:        "open",
		MatchedRuleId: event.MatchedRuleId,
	}).Insert()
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
	err := dao.SysSecurityIpBlock.Ctx(ctx).
		Fields("id, reason").
		Where(do.SysSecurityIpBlock{TenantId: tenantId, Ip: ip, Status: 1}).
		Where("(expires_at IS NULL OR expires_at > NOW())").
		Scan(&row)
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
	err := dao.SysSecurityAccountLock.Ctx(ctx).
		Fields("id, reason").
		Where(do.SysSecurityAccountLock{TenantId: tenantId, Status: 1}).
		Where("(expires_at IS NULL OR expires_at > NOW())").
		Where("((? <> '' AND username = ?) OR (? > 0 AND user_id = ?))", username, username, userId, userId).
		Scan(&row)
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
	value, err := dao.SysLoginLog.Ctx(ctx).
		Where(do.SysLoginLog{TenantId: tenantId, Username: username, Status: 2}).
		Where("login_time >= ?", gtime.Now().Add(-time.Duration(lockMinutes)*time.Minute)).
		Count()
	if err != nil {
		return err
	}
	if value+1 < maxAttempts {
		return nil
	}
	_, err = dao.SysSecurityAccountLock.Ctx(ctx).Data(do.SysSecurityAccountLock{
		Id:        utility.GenID(),
		TenantId:  tenantId,
		Username:  username,
		UserId:    userId,
		Reason:    "登录失败次数过多",
		ExpiresAt: gtime.Now().Add(time.Duration(lockMinutes) * time.Minute),
		Status:    1,
	}).Insert()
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
	buildModel := func() *gdb.Model {
		model := dao.SysSecurityEvent.Ctx(ctx).Where(do.SysSecurityEvent{TenantId: tenantId})
		if req.AttackType != "" {
			model = model.Where("attack_type", req.AttackType)
		}
		if req.RiskLevel != "" {
			model = model.Where("risk_level", req.RiskLevel)
		}
		if req.Status != "" {
			model = model.Where("status", req.Status)
		}
		if req.SourceIp != "" {
			model = model.Where("source_ip ILIKE ?", "%"+strings.TrimSpace(req.SourceIp)+"%")
		}
		if req.Username != "" {
			model = model.Where("username ILIKE ?", "%"+strings.TrimSpace(req.Username)+"%")
		}
		return model
	}
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []v1.SecurityEventItem
	if err := buildModel().
		Fields(`id, event_type, attack_type, risk_level, risk_score, source_ip, username,
		        COALESCE(user_id, 0) AS user_id, path, method, user_agent, evidence::text AS evidence,
		        status, COALESCE(matched_rule_id, 0) AS matched_rule_id,
		        COALESCE(handled_by, 0) AS handled_by, handled_remark, created_at, handled_at`).
		Order("created_at DESC, id DESC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.SecurityEventItem{}
	}
	return &v1.SecurityEventListRes{Items: items, Total: total}, nil
}

func (s *sSecurity) SetEventStatus(ctx context.Context, req *v1.SecurityEventStatusReq) error {
	_, err := dao.SysSecurityEvent.Ctx(ctx).
		Where(do.SysSecurityEvent{Id: req.Id, TenantId: tenantIdFromContext(ctx)}).
		Data(do.SysSecurityEvent{
			Status:        req.Status,
			HandledBy:     userIdFromContext(ctx),
			HandledRemark: req.Remark,
			HandledAt:     gtime.Now(),
		}).
		Update()
	return err
}

func (s *sSecurity) BlockIpList(ctx context.Context, req *v1.SecurityBlockIpListReq) (*v1.SecurityBlockIpListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	buildModel := func() *gdb.Model {
		model := dao.SysSecurityIpBlock.Ctx(ctx).Where(do.SysSecurityIpBlock{TenantId: tenantId})
		if req.Ip != "" {
			model = model.Where("ip ILIKE ?", "%"+strings.TrimSpace(req.Ip)+"%")
		}
		if req.Status >= 0 {
			model = model.Where("status", req.Status)
		}
		return model
	}
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []v1.SecurityBlockIpItem
	if err := buildModel().
		Fields("id, ip, reason, source, expires_at, status, created_at").
		Order("created_at DESC, id DESC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.SecurityBlockIpItem{}
	}
	return &v1.SecurityBlockIpListRes{Items: items, Total: total}, nil
}

func (s *sSecurity) BlockIpEdit(ctx context.Context, req *v1.SecurityBlockIpEditReq) (*v1.SecurityBlockIpEditRes, error) {
	tenantId := tenantIdFromContext(ctx)
	id := req.Id
	expiresAt, err := parseSecurityExpiresAt(req.ExpiresAt)
	if err != nil {
		return nil, err
	}
	if id > 0 {
		_, err := dao.SysSecurityIpBlock.Ctx(ctx).
			Where(do.SysSecurityIpBlock{Id: id, TenantId: tenantId}).
			Data(do.SysSecurityIpBlock{
				Ip:        req.Ip,
				Reason:    req.Reason,
				Source:    req.Source,
				ExpiresAt: expiresAt,
				Status:    req.Status,
				UpdatedBy: userIdFromContext(ctx),
			}).
			Update()
		if err == nil && expiresAt == nil {
			err = clearSecurityBlockExpiresAt(ctx, tenantId, id)
		}
		return &v1.SecurityBlockIpEditRes{Id: id}, err
	}
	id = utility.GenID()
	_, err = dao.SysSecurityIpBlock.Ctx(ctx).Data(do.SysSecurityIpBlock{
		Id:        id,
		TenantId:  tenantId,
		Ip:        req.Ip,
		Reason:    req.Reason,
		Source:    req.Source,
		ExpiresAt: expiresAt,
		Status:    req.Status,
		CreatedBy: userIdFromContext(ctx),
	}).Insert()
	return &v1.SecurityBlockIpEditRes{Id: id}, err
}

func parseSecurityExpiresAt(value string) (*gtime.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	expiresAt := gtime.NewFromStr(value)
	if expiresAt == nil {
		return nil, fmt.Errorf("无效的封禁过期时间")
	}
	return expiresAt, nil
}

func clearSecurityBlockExpiresAt(ctx context.Context, tenantId string, id int64) error {
	_, err := dao.SysSecurityIpBlock.Ctx(ctx).
		Where(do.SysSecurityIpBlock{Id: id, TenantId: tenantId}).
		Data("expires_at", nil).
		Update()
	return err
}

func (s *sSecurity) BlockIpDelete(ctx context.Context, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	for _, id := range ids {
		if _, err := dao.SysSecurityIpBlock.Ctx(ctx).
			Where(do.SysSecurityIpBlock{Id: id, TenantId: tenantId}).
			Data(do.SysSecurityIpBlock{DeletedBy: userIdFromContext(ctx)}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.SysSecurityIpBlock.Ctx(ctx).
			Where(do.SysSecurityIpBlock{Id: id, TenantId: tenantId}).
			Delete(); err != nil {
			return err
		}
	}
	return nil
}

func (s *sSecurity) AccountUnlock(ctx context.Context, req *v1.SecurityAccountUnlockReq) error {
	tenantId := tenantIdFromContext(ctx)
	model := dao.SysSecurityAccountLock.Ctx(ctx).Where(do.SysSecurityAccountLock{TenantId: tenantId, Status: 1})
	if req.UserId > 0 {
		model = model.Where("user_id", req.UserId)
	} else {
		model = model.Where("username", req.Username)
	}
	_, err := model.Data(do.SysSecurityAccountLock{Status: 0, UpdatedBy: userIdFromContext(ctx)}).Update()
	return err
}

func (s *sSecurity) Stats(ctx context.Context, req *v1.SecurityStatsReq) (*v1.SecurityStatsRes, error) {
	tenantId := tenantIdFromContext(ctx)
	res := &v1.SecurityStatsRes{}
	openCount, err := dao.SysSecurityEvent.Ctx(ctx).
		Where(do.SysSecurityEvent{TenantId: tenantId, Status: "open"}).
		Count()
	if err != nil {
		return nil, err
	}
	highCount, err := dao.SysSecurityEvent.Ctx(ctx).
		Where(do.SysSecurityEvent{TenantId: tenantId, RiskLevel: "high"}).
		Where("created_at >= ?", gtime.Now().Add(-time.Duration(req.Days)*24*time.Hour)).
		Count()
	if err != nil {
		return nil, err
	}
	blockCount, err := dao.SysSecurityIpBlock.Ctx(ctx).
		Where(do.SysSecurityIpBlock{TenantId: tenantId, Status: 1}).
		Where("(expires_at IS NULL OR expires_at > NOW())").
		Count()
	if err != nil {
		return nil, err
	}
	lockCount, err := dao.SysSecurityAccountLock.Ctx(ctx).
		Where(do.SysSecurityAccountLock{TenantId: tenantId, Status: 1}).
		Where("(expires_at IS NULL OR expires_at > NOW())").
		Count()
	if err != nil {
		return nil, err
	}
	res.OpenEvents = openCount
	res.HighRiskEvents = highCount
	res.BlockedIps = blockCount
	res.LockedAccounts = lockCount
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
