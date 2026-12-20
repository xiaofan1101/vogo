package session

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/iplocation"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemguard "vogo/internal/service/system/guard"
	"vogo/utility/batchids"
	"vogo/utility/viewtime"
)

type Service struct{}

// onlineRedis 是在线会话索引使用的 Redis 命令入口；索引的读写都用固定的 Lua 脚本，不使用 SCAN/KEYS。
type onlineRedis interface {
	Do(ctx context.Context, command string, args ...any) (*gvar.Var, error)
}

type onlineSessionReader interface {
	Get(ctx context.Context, key string) (*gvar.Var, error)
}

// onlineRedisStore 返回在线会话使用的 Redis；测试换成记录命令的包装以确认没有扫描整个 Redis。
var onlineRedisStore = func() onlineRedis { return g.Redis() }

type adminSessionLogoutAuthority interface {
	adminSessionMatches(ctx context.Context, tenantId string, userId int64, sessionId string) (bool, error)
	advanceAdminSessionVersionIfCurrent(ctx context.Context, tenantId string, userId, expectedVersion int64) (bool, error)
	cleanupAdminSessionMarker(ctx context.Context, tenantId string, userId int64, sessionId string)
	cleanupAllAdminSessions(ctx context.Context, tenantId string, userId int64)
}

func New() *Service { return &Service{} }

const (
	// onlineMaxSessionsPerUser 单个账号同时保留的会话数。多端登录通常不超过几个，超过时淘汰最早登录的会话并让它立即失效，
	// 防止一个账号反复登录把会话和索引无限撑大。
	onlineMaxSessionsPerUser = 10
	// onlineListMaxSessions 在线用户列表一次最多读取的会话数（按到期时间从晚到早），列表不随租户会话数无限增长。
	onlineListMaxSessions = 1000
	// onlineListFetchBatch 读取会话详情时每次 MGET 的键数。
	onlineListFetchBatch = 200
)

// 在线会话的 Redis 布局（都按租户和账号定位，任何操作都不需要扫描整个 Redis）：
//   - vogo:online:session:{租户}:{账号}:{会话}：会话详情，TTL 与刷新令牌一致，鉴权中间件只读这一键；
//   - vogo:online:user-index:{租户}:{账号}：账号的会话索引，ZSET 成员为会话 ID，分数为登录时间（毫秒），用于上限淘汰和整号下线；
//   - vogo:online:tenant-index:{租户}：租户的会话索引，ZSET 成员为“账号:会话”，分数为到期时间（秒），用于统计和列表。
//
// 所有写会话的路径都通过下面的脚本同时维护会话键和两个索引。
const (
	// onlineSaveScript KEYS: 会话键、账号索引、租户索引；ARGV: 会话数据、TTL 秒、当前秒、到期秒、会话 ID、是否单会话、
	// 单账号会话上限、会话键前缀、租户索引成员前缀、登录毫秒。返回被淘汰的会话数。
	onlineSaveScript = `
local ttl = tonumber(ARGV[2])
redis.call('ZREMRANGEBYSCORE', KEYS[3], '-inf', ARGV[3])
for _, sid in ipairs(redis.call('ZRANGE', KEYS[2], 0, -1)) do
  if sid == ARGV[5] or redis.call('EXISTS', ARGV[8] .. sid) == 0 then
    redis.call('ZREM', KEYS[2], sid)
    redis.call('ZREM', KEYS[3], ARGV[9] .. sid)
  end
end
local evicted = {}
if ARGV[6] == '1' then
  evicted = redis.call('ZRANGE', KEYS[2], 0, -1)
else
  local over = redis.call('ZCARD', KEYS[2]) - tonumber(ARGV[7]) + 1
  if over > 0 then evicted = redis.call('ZRANGE', KEYS[2], 0, over - 1) end
end
for _, sid in ipairs(evicted) do
  redis.call('DEL', ARGV[8] .. sid)
  redis.call('ZREM', KEYS[2], sid)
  redis.call('ZREM', KEYS[3], ARGV[9] .. sid)
end
redis.call('SET', KEYS[1], ARGV[1], 'EX', ttl)
redis.call('ZADD', KEYS[2], ARGV[10], ARGV[5])
redis.call('ZADD', KEYS[3], ARGV[4], ARGV[9] .. ARGV[5])
for i = 2, 3 do
  if redis.call('TTL', KEYS[i]) < ttl then redis.call('EXPIRE', KEYS[i], ttl) end
end
return #evicted`

	// onlineRemoveScript KEYS: 会话键、账号索引、租户索引；ARGV: 会话 ID、租户索引成员。
	onlineRemoveScript = `
redis.call('DEL', KEYS[1])
redis.call('ZREM', KEYS[2], ARGV[1])
redis.call('ZREM', KEYS[3], ARGV[2])
return 1`

	// onlineRemoveAllScript KEYS: 账号索引、租户索引；ARGV: 会话键前缀、租户索引成员前缀。返回删除的会话数。
	onlineRemoveAllScript = `
local sids = redis.call('ZRANGE', KEYS[1], 0, -1)
for _, sid in ipairs(sids) do
  redis.call('DEL', ARGV[1] .. sid)
  redis.call('ZREM', KEYS[2], ARGV[2] .. sid)
end
redis.call('DEL', KEYS[1])
return #sids`

	// onlineCountScript KEYS: 租户索引；ARGV: 当前秒。先清理到期成员再计数。
	onlineCountScript = `
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', ARGV[1])
return redis.call('ZCARD', KEYS[1])`

	// onlineListScript KEYS: 租户索引；ARGV: 当前秒、最多返回的成员数。先清理到期成员，再按到期时间从晚到早返回。
	onlineListScript = `
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', ARGV[1])
return redis.call('ZREVRANGE', KEYS[1], 0, tonumber(ARGV[2]) - 1)`
)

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
	return onlineSessionKeyPrefix(tenantId, userId) + sessionId
}

// 在线会话三类键的前缀，布局见上方说明。
const (
	onlineSessionKeyBase     = "vogo:online:session:"
	onlineUserIndexKeyBase   = "vogo:online:user-index:"
	onlineTenantIndexKeyBase = "vogo:online:tenant-index:"
)

func onlineSessionKeyPrefix(tenantId string, userId int64) string {
	return fmt.Sprintf("%s%s:%d:", onlineSessionKeyBase, tenantId, userId)
}

func onlineUserIndexKey(tenantId string, userId int64) string {
	return fmt.Sprintf("%s%s:%d", onlineUserIndexKeyBase, tenantId, userId)
}

func onlineTenantIndexKey(tenantId string) string {
	return onlineTenantIndexKeyBase + tenantId
}

// onlineTenantMemberPrefix 租户索引成员的账号前缀，成员为“账号:会话”。
func onlineTenantMemberPrefix(userId int64) string {
	return strconv.FormatInt(userId, 10) + ":"
}

// SaveSession 保存在线会话到 Redis
func (s *Service) SaveSession(ctx context.Context, tenantId string, userId int64, sessionId, username, realName, ip, userAgent string, ttl int, singleSessionOnly bool) error {
	session := onlineSession{
		UserId:    userId,
		SessionId: sessionId,
		Username:  username,
		RealName:  realName,
		Ip:        ip,
		UserAgent: userAgent,
		// 存成 UTC 的 RFC 3339，在线用户列表原样返回给前端。
		LoginTime: viewtime.Format(gtime.Now()),
	}

	data, err := json.Marshal(session)
	if err != nil {
		return err
	}

	if ttl <= 0 {
		return systemaccess.AccountSessionUnavailableError(systemaccess.AccountEffectiveStatusExpired)
	}

	return saveOnlineSessionWithStore(
		ctx,
		onlineRedisStore(),
		tenantId,
		userId,
		sessionId,
		string(data),
		int64(ttl),
		singleSessionOnly,
		time.Now(),
	)
}

// saveOnlineSessionWithStore 原子地写入会话键并维护两个索引：单会话模式撤销该账号其他全部会话，
// 多会话模式超出 onlineMaxSessionsPerUser 时淘汰最早登录的会话（删除会话键，鉴权立即失败）。
func saveOnlineSessionWithStore(
	ctx context.Context,
	store onlineRedis,
	tenantId string,
	userId int64,
	sessionId string,
	data string,
	ttl int64,
	singleSessionOnly bool,
	now time.Time,
) error {
	single := "0"
	if singleSessionOnly {
		single = "1"
	}
	_, err := store.Do(ctx, "EVAL", onlineSaveScript, 3,
		onlineSessionKey(tenantId, userId, sessionId), onlineUserIndexKey(tenantId, userId), onlineTenantIndexKey(tenantId),
		data, ttl, now.Unix(), now.Unix()+ttl, sessionId, single, onlineMaxSessionsPerUser,
		onlineSessionKeyPrefix(tenantId, userId), onlineTenantMemberPrefix(userId), now.UnixMilli(),
	)
	return err
}

// LogoutSession 仅允许仍匹配 Redis 标记和数据库权威版本的当前会话递增账号会话版本。
// 旧会话重复登出只清理自己的 Redis 标记，不能撤销同账号的新会话。
func (s *Service) LogoutSession(ctx context.Context, tenantId string, userId int64, sessionId string, sessionVersion int64) error {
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

func (s *Service) adminSessionMatches(ctx context.Context, tenantId string, userId int64, sessionId string) (bool, error) {
	return matchOnlineSessionWithStore(ctx, g.Redis(), tenantId, userId, sessionId)
}

func (s *Service) advanceAdminSessionVersionIfCurrent(ctx context.Context, tenantId string, userId, expectedVersion int64) (bool, error) {
	return advanceAdminSessionVersionIfCurrent(ctx, tenantId, userId, expectedVersion)
}

func (s *Service) cleanupAdminSessionMarker(ctx context.Context, tenantId string, userId int64, sessionId string) {
	if err := removeOnlineSessionMarkerWithStore(ctx, onlineRedisStore(), tenantId, userId, sessionId); err != nil {
		g.Log().Warningf(ctx, "清理后台在线会话标记失败 tenantId=%s userId=%d error=%s", tenantId, userId, safelog.DiagnosticError(err))
	}
}

func (s *Service) cleanupAllAdminSessions(ctx context.Context, tenantId string, userId int64) {
	CleanupAdminSessionCache(ctx, tenantId, userId)
}

// RemoveStaleSession 会话版本已过期的请求只删除它自己的在线标记，同账号重新登录的会话不受影响。
func (s *Service) RemoveStaleSession(ctx context.Context, tenantId string, userId int64, sessionId string) error {
	return removeOnlineSessionMarkerWithStore(ctx, onlineRedisStore(), tenantId, userId, sessionId)
}

// CleanupSession 只清理 Redis 缓存，不承担安全撤销；调用前必须已在数据库提交会话版本递增。
func (s *Service) CleanupSession(ctx context.Context, tenantId string, userId int64) error {
	return removeOnlineSessionsWithStore(ctx, onlineRedisStore(), tenantId, userId)
}

func CleanupAdminSessionCache(ctx context.Context, tenantId string, userId int64) {
	if err := onlineSvc.CleanupSession(ctx, tenantId, userId); err != nil {
		g.Log().Warningf(ctx, "清理后台在线会话缓存失败 tenantId=%s userId=%d error=%s", tenantId, userId, safelog.DiagnosticError(err))
	}
}

// removeOnlineSessionMarkerWithStore 删除一个会话键并从两个索引中移除它。
func removeOnlineSessionMarkerWithStore(
	ctx context.Context,
	store onlineRedis,
	tenantId string,
	userId int64,
	sessionId string,
) error {
	if tenantId == "" || userId <= 0 || sessionId == "" {
		return nil
	}
	_, err := store.Do(ctx, "EVAL", onlineRemoveScript, 3,
		onlineSessionKey(tenantId, userId, sessionId), onlineUserIndexKey(tenantId, userId), onlineTenantIndexKey(tenantId),
		sessionId, onlineTenantMemberPrefix(userId)+sessionId,
	)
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

// removeOnlineSessionsWithStore 按账号索引删除该账号的全部会话，并从租户索引中移除。
func removeOnlineSessionsWithStore(ctx context.Context, store onlineRedis, tenantId string, userId int64) error {
	if tenantId == "" || userId <= 0 {
		return nil
	}
	_, err := store.Do(ctx, "EVAL", onlineRemoveAllScript, 2,
		onlineUserIndexKey(tenantId, userId), onlineTenantIndexKey(tenantId),
		onlineSessionKeyPrefix(tenantId, userId), onlineTenantMemberPrefix(userId),
	)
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

// MatchSession 校验 Redis 在线会话标记；数据库权威版本由后续 AccountGuard 在现有账号事务中校验。
func (s *Service) MatchSession(ctx context.Context, tenantId string, userId int64, sessionId string) bool {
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
func (s *Service) List(ctx context.Context) (*model.OnlineListOutput, error) {
	tenantId := bizctx.TenantID(ctx)
	sessions, err := listOnlineSessionsWithStore(ctx, onlineRedisStore(), tenantId, time.Now())
	if err != nil {
		return nil, err
	}
	sessions, err = visibleOnlineItems(ctx, tenantId, sessions)
	if err != nil {
		return nil, err
	}
	// 只解析有权查看的会话，原始 User-Agent 和会话标识留在服务端。
	items := make([]model.OnlineItem, 0, len(sessions))
	for _, session := range sessions {
		browser, osName := systemauditlog.ParseLoginUserAgent(session.UserAgent)
		items = append(items, model.OnlineItem{
			UserId: session.UserId, Username: session.Username, RealName: session.RealName,
			Ip: session.Ip, Location: i18n.T(ctx, iplocation.Lookup(session.Ip), nil),
			Browser: browser, Os: osName, LoginTime: session.LoginTime,
		})
	}
	return &model.OnlineListOutput{Items: items, Total: len(items)}, nil
}

// listOnlineSessionsWithStore 按租户索引读取未到期的会话，最多 onlineListMaxSessions 个；索引里已经没有会话键的成员
// （例如 Redis 内存淘汰）顺手移出索引。
func listOnlineSessionsWithStore(ctx context.Context, store onlineRedis, tenantId string, now time.Time) ([]onlineSession, error) {
	if tenantId == "" {
		return []onlineSession{}, nil
	}
	indexKey := onlineTenantIndexKey(tenantId)
	result, err := store.Do(ctx, "EVAL", onlineListScript, 1, indexKey, now.Unix(), onlineListMaxSessions)
	if err != nil {
		return nil, err
	}
	members := gconv.Strings(result.Interfaces())
	sessions := make([]onlineSession, 0, len(members))
	var missing []any
	for start := 0; start < len(members); start += onlineListFetchBatch {
		batch := members[start:min(start+onlineListFetchBatch, len(members))]
		keys := make([]any, 0, len(batch))
		for _, member := range batch {
			keys = append(keys, onlineSessionKeyBase+tenantId+":"+member)
		}
		values, err := store.Do(ctx, "MGET", keys...)
		if err != nil {
			return nil, err
		}
		for i, value := range values.Strings() {
			var session onlineSession
			if value == "" || json.Unmarshal([]byte(value), &session) != nil || !onlineTenantMemberMatches(batch[i], session) {
				missing = append(missing, batch[i])
				continue
			}
			sessions = append(sessions, session)
		}
	}
	if len(missing) > 0 {
		if _, err := store.Do(ctx, "ZREM", append([]any{indexKey}, missing...)...); err != nil {
			g.Log().Warningf(ctx, "清理在线会话索引失败 tenantId=%s error=%s", tenantId, safelog.DiagnosticError(err))
		}
	}
	return sessions, nil
}

func onlineTenantMemberMatches(member string, session onlineSession) bool {
	userPart, sessionId, ok := strings.Cut(member, ":")
	return ok && userPart == strconv.FormatInt(session.UserId, 10) && onlineSessionMatches(session, sessionId)
}

// visibleOnlineItems 只保留操作人数据范围内账号的会话，用户名、姓名按用户字段权限返回。
func visibleOnlineItems(ctx context.Context, tenantId string, items []onlineSession) ([]onlineSession, error) {
	policy, err := systemaccess.CurrentFieldPolicy(ctx)
	if err != nil {
		return nil, err
	}
	userIds := make([]int64, 0, len(items))
	for _, item := range items {
		userIds = append(userIds, item.UserId)
	}
	userIds = batchids.UniqueInt64s(userIds)
	visible := userIds
	err = tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil || scope.Scope == systemaccess.DataScopeAll || len(userIds) == 0 {
			return err
		}
		query := dao.AdminUser.Ctx(ctx).TX(tx).As("u").Where("u.tenant_id", tenantId).WhereIn("u.id", userIds).Fields("u.id")
		values, err := systemaccess.ApplyDataScopeModelCondition(query, systemaccess.DataScopeColumns{Alias: "u", UserIdColumn: "id", DeptIdColumn: "dept_id"}, scope).Array()
		visible = gconv.Int64s(values)
		return err
	})
	if err != nil {
		return nil, err
	}
	return filterOnlineItems(items, visible, policy.Visible("system:user.username"), policy.Visible("system:user.realName")), nil
}

func filterOnlineItems(items []onlineSession, visibleUserIds []int64, showUsername, showRealName bool) []onlineSession {
	result := make([]onlineSession, 0, len(items))
	for _, item := range items {
		if !batchids.Contains(visibleUserIds, item.UserId) {
			continue
		}
		if !showUsername {
			item.Username = ""
		}
		if !showRealName {
			item.RealName = ""
		}
		result = append(result, item)
	}
	return result
}

// Kick 踢出在线用户；与锁定账号一样检查账号存在、数据范围和内置管理员保护。
// Kick 让一批账号的所有会话下线。逐个复核账号存在、数据范围和可管理性，任一个不符合时整批不变。
func (s *Service) Kick(ctx context.Context, userIds []int64) error {
	userIds, err := batchids.NormalizeInt64(userIds)
	if err != nil {
		return err
	}
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	err = tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		superRoleId, err := systemaccess.PlatformSuperAdminRoleIdTx(ctx, tx, tenantId, false)
		if err != nil {
			return err
		}
		for _, userId := range userIds {
			if err := systemguard.EnsureUserExistsTx(ctx, tx, tenantId, userId); err != nil {
				return err
			}
			if err := systemaccess.CheckUserDataScopeAccessTx(ctx, tx, userId); err != nil {
				return err
			}
			if _, err = systemguard.EnsureAccountManageableTx(ctx, tx, tenantId, requestContext.UserID, superRoleId, userId); err != nil {
				return err
			}
		}
		// 整批核对通过后再递增会话版本，避免外层事务里留下踢了一半的结果。
		for _, userId := range userIds {
			if err := BumpAdminSessionVersionTx(ctx, tx, tenantId, userId); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	// 在外层事务里调用时（账号安全的批量下线）提交后再清缓存。
	tenancy.AfterCommit(ctx, func(ctx context.Context) {
		for _, userId := range userIds {
			CleanupAdminSessionCache(ctx, tenantId, userId)
		}
	})
	return nil
}

// OnlineCount 获取当前租户的在线会话数：按租户索引清理到期成员后计数，不扫描 Redis。
func (s *Service) OnlineCount(ctx context.Context, tenantId string) int {
	count, err := countOnlineSessionsWithStore(ctx, onlineRedisStore(), tenantId, time.Now())
	if err != nil {
		g.Log().Warningf(ctx, "统计在线会话失败 tenantId=%s error=%s", tenantId, safelog.DiagnosticError(err))
		return 0
	}
	return count
}

func countOnlineSessionsWithStore(ctx context.Context, store onlineRedis, tenantId string, now time.Time) (int, error) {
	if tenantId == "" {
		return 0, nil
	}
	result, err := store.Do(ctx, "EVAL", onlineCountScript, 1, onlineTenantIndexKey(tenantId), now.Unix())
	if err != nil {
		return 0, err
	}
	return result.Int(), nil
}
