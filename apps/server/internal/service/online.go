package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	v1 "vogo/api/admin/monitor"
	"vogo/internal/consts"
)

type sOnline struct{}

var onlineService = &sOnline{}

func Online() *sOnline {
	return onlineService
}

// onlineSession Redis 中存储的会话信息
type onlineSession struct {
	UserId    int64  `json:"userId"`
	SessionId string `json:"sessionId"`
	Username  string `json:"username"`
	RealName  string `json:"realName"`
	Ip        string `json:"ip"`
	UserAgent string `json:"userAgent"`
	LoginTime string `json:"loginTime"`
}

func onlineKey(tenantId string, userId int64) string {
	return fmt.Sprintf("online:%s:%d", tenantId, userId)
}

func onlineSessionKey(tenantId string, userId int64, sessionId string) string {
	return fmt.Sprintf("online:%s:%d:%s", tenantId, userId, sessionId)
}

// SaveSession 保存在线会话到 Redis
func (s *sOnline) SaveSession(ctx context.Context, tenantId string, userId int64, sessionId, username, realName, ip, userAgent string, validUntil *gtime.Time) error {
	session := onlineSession{
		UserId:    userId,
		SessionId: sessionId,
		Username:  username,
		RealName:  realName,
		Ip:        ip,
		UserAgent: userAgent,
		LoginTime: time.Now().Format("2006-01-02 15:04:05"),
	}

	data, err := json.Marshal(session)
	if err != nil {
		return err
	}

	ttl := capAccountLifetimeSeconds(Auth().RefreshTokenMaxAgeSecondsForTenant(ctx, tenantId), validUntil)
	if ttl <= 0 {
		return accountSessionUnavailableError(AccountEffectiveStatusExpired)
	}

	key := onlineKey(tenantId, userId)
	if !Config().RuntimeBoolForTenant(ctx, tenantId, "auth.singleSessionOnly", "", false) {
		key = onlineSessionKey(tenantId, userId, sessionId)
	}
	_, err = g.Redis().Set(ctx, key, string(data))
	if err != nil {
		return err
	}
	_, err = g.Redis().Expire(ctx, key, int64(ttl))
	return err
}

// RemoveSession 移除在线会话
func (s *sOnline) RemoveSession(ctx context.Context, tenantId string, userId int64) error {
	if _, err := g.Redis().Del(ctx, onlineKey(tenantId, userId)); err != nil {
		return err
	}
	pattern := fmt.Sprintf("online:%s:%d:*", tenantId, userId)
	return s.deleteSessionKeysByPattern(ctx, pattern)
}

// IsOnline 检查用户是否在线
func (s *sOnline) IsOnline(ctx context.Context, tenantId string, userId int64) bool {
	val, err := g.Redis().Exists(ctx, onlineKey(tenantId, userId))
	if err != nil {
		return false
	}
	return val > 0
}

func onlineSessionMatches(session onlineSession, sessionId string) bool {
	return sessionId != "" && session.SessionId == sessionId
}

func onlineSessionValueMatches(value string, sessionId string) bool {
	if value == "" {
		return false
	}
	var session onlineSession
	if err := json.Unmarshal([]byte(value), &session); err != nil {
		return false
	}
	return onlineSessionMatches(session, sessionId)
}

func onlineSessionValuesMatch(legacyValue, currentValue, sessionId string) bool {
	if onlineSessionValueMatches(legacyValue, sessionId) {
		return true
	}
	return onlineSessionValueMatches(currentValue, sessionId)
}

func parseOnlineScanPage(scanResult []interface{}) (cursor uint64, keys []string, ok bool) {
	if len(scanResult) != 2 {
		return 0, nil, false
	}
	return gconv.Uint64(scanResult[0]), gconv.Strings(scanResult[1]), true
}

// MatchSession 检查 token 中的会话 ID 是否仍是当前有效会话。
func (s *sOnline) MatchSession(ctx context.Context, tenantId string, userId int64, sessionId string) bool {
	if sessionId == "" {
		return false
	}

	legacyValue := ""
	val, err := g.Redis().Get(ctx, onlineKey(tenantId, userId))
	if err == nil && !val.IsEmpty() {
		legacyValue = val.String()
	}

	currentValue := ""
	val, err = g.Redis().Get(ctx, onlineSessionKey(tenantId, userId, sessionId))
	if err == nil && !val.IsEmpty() {
		currentValue = val.String()
	}
	return onlineSessionValuesMatch(legacyValue, currentValue, sessionId)
}

// List 获取在线用户列表
func (s *sOnline) List(ctx context.Context) (*v1.OnlineListRes, error) {
	r := g.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()

	pattern := fmt.Sprintf("online:%s:*", tenantId)
	var cursor uint64
	var items []v1.OnlineItem

	for {
		result, err := g.Redis().Do(ctx, "SCAN", cursor, "MATCH", pattern, "COUNT", 100)
		if err != nil {
			return nil, err
		}
		nextCursor, keys, ok := parseOnlineScanPage(result.Interfaces())
		if !ok {
			return nil, gerror.New("Redis SCAN 返回格式不正确")
		}
		cursor = nextCursor

		for _, key := range keys {
			val, err := g.Redis().Get(ctx, key)
			if err != nil || val.IsEmpty() {
				continue
			}
			var session onlineSession
			if err := json.Unmarshal([]byte(val.String()), &session); err != nil {
				continue
			}
			items = append(items, v1.OnlineItem{
				UserId:    session.UserId,
				Username:  session.Username,
				RealName:  session.RealName,
				Ip:        session.Ip,
				UserAgent: session.UserAgent,
				LoginTime: session.LoginTime,
			})
		}

		if cursor == 0 {
			break
		}
	}

	if items == nil {
		items = []v1.OnlineItem{}
	}

	return &v1.OnlineListRes{Items: items, Total: len(items)}, nil
}

// Kick 踢出在线用户
func (s *sOnline) Kick(ctx context.Context, userId int64) error {
	r := g.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	return s.RemoveSession(ctx, tenantId, userId)
}

func (s *sOnline) deleteSessionKeysByPattern(ctx context.Context, pattern string) error {
	var cursor uint64
	for {
		result, err := g.Redis().Do(ctx, "SCAN", cursor, "MATCH", pattern, "COUNT", 100)
		if err != nil {
			return err
		}
		nextCursor, keys, ok := parseOnlineScanPage(result.Interfaces())
		if !ok {
			return gerror.New("Redis SCAN 返回格式不正确")
		}
		cursor = nextCursor
		for _, key := range keys {
			_, _ = g.Redis().Del(ctx, key)
		}
		if cursor == 0 {
			return nil
		}
	}
}

// OnlineCount 获取当前租户在线用户数
func (s *sOnline) OnlineCount(ctx context.Context, tenantId string) int {
	pattern := fmt.Sprintf("online:%s:*", tenantId)
	count := 0
	var cursor uint64

	for {
		result, err := g.Redis().Do(ctx, "SCAN", cursor, "MATCH", pattern, "COUNT", 100)
		if err != nil {
			break
		}
		nextCursor, keys, ok := parseOnlineScanPage(result.Interfaces())
		if !ok {
			break
		}
		cursor = nextCursor
		count += len(keys)
		if cursor == 0 {
			break
		}
	}

	return count
}
