package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gredis"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/bizctx"
	"vogo/internal/model"
	"vogo/internal/security/safelog"
)

type sOnline struct{}

type onlineSessionStore interface {
	Del(ctx context.Context, keys ...string) (int64, error)
	Scan(ctx context.Context, cursor uint64, option ...gredis.ScanOption) (uint64, []string, error)
	SetEX(ctx context.Context, key string, value any, ttlInSeconds int64) error
}

type onlineSessionReader interface {
	Get(ctx context.Context, key string) (*gvar.Var, error)
}

type redisScanDeleteStore interface {
	Do(ctx context.Context, command string, args ...any) (*gvar.Var, error)
	Del(ctx context.Context, keys ...string) (int64, error)
}

type adminSessionLogoutAuthority interface {
	adminSessionMatches(ctx context.Context, tenantId string, userId int64, sessionId string) (bool, error)
	advanceAdminSessionVersionIfCurrent(ctx context.Context, tenantId string, userId, expectedVersion int64) (bool, error)
	cleanupAdminSessionMarker(ctx context.Context, tenantId string, userId int64, sessionId string)
	cleanupAllAdminSessions(ctx context.Context, tenantId string, userId int64)
}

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

func onlineSessionKey(tenantId string, userId int64, sessionId string) string {
	return fmt.Sprintf("online:%s:%d:%s", tenantId, userId, sessionId)
}

// SaveSession 保存在线会话到 Redis
func (s *sOnline) SaveSession(ctx context.Context, tenantId string, userId int64, sessionId, username, realName, ip, userAgent string, ttl int, singleSessionOnly bool) error {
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

	if ttl <= 0 {
		return accountSessionUnavailableError(AccountEffectiveStatusExpired)
	}

	return saveOnlineSessionWithStore(
		ctx,
		g.Redis(),
		tenantId,
		userId,
		sessionId,
		string(data),
		int64(ttl),
		singleSessionOnly,
	)
}

func saveOnlineSessionWithStore(
	ctx context.Context,
	store onlineSessionStore,
	tenantId string,
	userId int64,
	sessionId string,
	data string,
	ttl int64,
	singleSessionOnly bool,
) error {
	key := onlineSessionKey(tenantId, userId, sessionId)
	if singleSessionOnly {
		if err := removeOnlineSessionsWithStore(ctx, store, tenantId, userId); err != nil {
			return err
		}
	}
	return store.SetEX(ctx, key, data, ttl)
}

// RemoveSession 递增数据库权威会话版本，并尽力清理 Redis 在线会话缓存。
func (s *sOnline) RemoveSession(ctx context.Context, tenantId string, userId int64) error {
	if err := advanceAdminSessionVersion(ctx, tenantId, userId); err != nil {
		return err
	}
	cleanupAdminSessionCache(ctx, tenantId, userId)
	return nil
}

// LogoutSession 仅允许仍匹配 Redis 标记和数据库权威版本的当前会话递增账号会话版本。
// 旧会话重复登出只清理自己的 Redis 标记，不能撤销同账号的新会话。
func (s *sOnline) LogoutSession(ctx context.Context, tenantId string, userId int64, sessionId string, sessionVersion int64) error {
	return logoutAdminSessionWithAuthority(ctx, s, tenantId, userId, sessionId, sessionVersion)
}

func logoutAdminSessionWithAuthority(
	ctx context.Context,
	authority adminSessionLogoutAuthority,
	tenantId string,
	userId int64,
	sessionId string,
	sessionVersion int64,
) error {
	if authority == nil || tenantId == "" || userId <= 0 || sessionId == "" || sessionVersion <= 0 {
		return nil
	}
	matches, err := authority.adminSessionMatches(ctx, tenantId, userId, sessionId)
	if err != nil {
		return err
	}
	if !matches {
		authority.cleanupAdminSessionMarker(ctx, tenantId, userId, sessionId)
		return nil
	}
	advanced, err := authority.advanceAdminSessionVersionIfCurrent(ctx, tenantId, userId, sessionVersion)
	if err != nil {
		return err
	}
	if !advanced {
		authority.cleanupAdminSessionMarker(ctx, tenantId, userId, sessionId)
		return nil
	}
	authority.cleanupAllAdminSessions(ctx, tenantId, userId)
	return nil
}

func (s *sOnline) adminSessionMatches(ctx context.Context, tenantId string, userId int64, sessionId string) (bool, error) {
	return matchOnlineSessionWithStore(ctx, g.Redis(), tenantId, userId, sessionId)
}

func (s *sOnline) advanceAdminSessionVersionIfCurrent(ctx context.Context, tenantId string, userId, expectedVersion int64) (bool, error) {
	return advanceAdminSessionVersionIfCurrent(ctx, tenantId, userId, expectedVersion)
}

func (s *sOnline) cleanupAdminSessionMarker(ctx context.Context, tenantId string, userId int64, sessionId string) {
	if err := removeOnlineSessionMarkerWithStore(ctx, g.Redis(), tenantId, userId, sessionId); err != nil {
		g.Log().Warningf(ctx, "清理后台在线会话标记失败 tenantId=%s userId=%d error=%s", tenantId, userId, safelog.DiagnosticError(err))
	}
}

func (s *sOnline) cleanupAllAdminSessions(ctx context.Context, tenantId string, userId int64) {
	cleanupAdminSessionCache(ctx, tenantId, userId)
}

// CleanupSession 只清理 Redis 缓存，不承担安全撤销；调用前必须已在数据库提交会话版本递增。
func (s *sOnline) CleanupSession(ctx context.Context, tenantId string, userId int64) error {
	return removeOnlineSessionsWithStore(ctx, g.Redis(), tenantId, userId)
}

func cleanupAdminSessionCache(ctx context.Context, tenantId string, userId int64) {
	if err := Online().CleanupSession(ctx, tenantId, userId); err != nil {
		g.Log().Warningf(ctx, "清理后台在线会话缓存失败 tenantId=%s userId=%d error=%s", tenantId, userId, safelog.DiagnosticError(err))
	}
}

func removeOnlineSessionMarkerWithStore(
	ctx context.Context,
	store onlineSessionStore,
	tenantId string,
	userId int64,
	sessionId string,
) error {
	if tenantId == "" || userId <= 0 || sessionId == "" {
		return nil
	}
	_, err := store.Del(ctx, onlineSessionKey(tenantId, userId, sessionId))
	return err
}

func matchOnlineSessionWithStore(
	ctx context.Context,
	store onlineSessionReader,
	tenantId string,
	userId int64,
	sessionId string,
) (bool, error) {
	if tenantId == "" || userId <= 0 || sessionId == "" {
		return false, nil
	}
	currentValue, err := store.Get(ctx, onlineSessionKey(tenantId, userId, sessionId))
	if err != nil {
		return false, err
	}
	return currentValue != nil && onlineSessionValueMatches(currentValue.String(), sessionId), nil
}

func removeOnlineSessionsWithStore(ctx context.Context, store onlineSessionStore, tenantId string, userId int64) error {
	pattern := fmt.Sprintf("online:%s:%d:*", tenantId, userId)
	var (
		cursor uint64
		keys   []string
	)
	for {
		nextCursor, page, err := store.Scan(ctx, cursor, gredis.ScanOption{Match: pattern, Count: 100})
		if err != nil {
			return err
		}
		keys = append(keys, page...)
		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}
	if len(keys) == 0 {
		return nil
	}
	_, err := store.Del(ctx, keys...)
	return err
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

func parseOnlineScanPage(scanResult []interface{}) (cursor uint64, keys []string, ok bool) {
	if len(scanResult) != 2 {
		return 0, nil, false
	}
	return gconv.Uint64(scanResult[0]), gconv.Strings(scanResult[1]), true
}

// MatchSession 校验 Redis 在线会话标记；数据库权威版本由后续 AccountGuard 在现有账号事务中校验。
func (s *sOnline) MatchSession(ctx context.Context, tenantId string, userId int64, sessionId string) bool {
	if sessionId == "" {
		return false
	}

	currentValue := ""
	val, err := g.Redis().Get(ctx, onlineSessionKey(tenantId, userId, sessionId))
	if err == nil && !val.IsEmpty() {
		currentValue = val.String()
	} else if err != nil {
		g.Log().Warningf(ctx, "读取后台在线会话失败 key=session error=%s", safelog.DiagnosticError(err))
	}
	return onlineSessionValueMatches(currentValue, sessionId)
}

// List 获取在线用户列表
func (s *sOnline) List(ctx context.Context) (*model.OnlineListOutput, error) {
	tenantId := bizctx.TenantID(ctx)

	pattern := fmt.Sprintf("online:%s:*:*", tenantId)
	var cursor uint64
	var items []model.OnlineItem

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
			items = append(items, model.OnlineItem{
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
		items = []model.OnlineItem{}
	}

	return &model.OnlineListOutput{Items: items, Total: len(items)}, nil
}

// Kick 踢出在线用户
func (s *sOnline) Kick(ctx context.Context, userId int64) error {
	tenantId := bizctx.TenantID(ctx)
	return s.RemoveSession(ctx, tenantId, userId)
}

func deleteRedisKeysByPattern(ctx context.Context, pattern string) error {
	return deleteRedisKeysByPatternWithStore(ctx, g.Redis(), pattern)
}

func deleteRedisKeysByPatternWithStore(ctx context.Context, store redisScanDeleteStore, pattern string) error {
	var cursor uint64
	for {
		result, err := store.Do(ctx, "SCAN", cursor, "MATCH", pattern, "COUNT", 100)
		if err != nil {
			return err
		}
		nextCursor, keys, ok := parseOnlineScanPage(result.Interfaces())
		if !ok {
			return gerror.New("Redis SCAN 返回格式不正确")
		}
		cursor = nextCursor
		for _, key := range keys {
			if _, err := store.Del(ctx, key); err != nil {
				return err
			}
		}
		if cursor == 0 {
			return nil
		}
	}
}

// OnlineCount 获取当前租户在线用户数
func (s *sOnline) OnlineCount(ctx context.Context, tenantId string) int {
	pattern := fmt.Sprintf("online:%s:*:*", tenantId)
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
