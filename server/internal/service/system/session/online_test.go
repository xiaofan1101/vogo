package session

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

type fakeOnlineSessionReader struct {
	values    map[string]string
	getErrors map[string]error
}

func (s *fakeOnlineSessionReader) Get(_ context.Context, key string) (*gvar.Var, error) {
	if err := s.getErrors[key]; err != nil {
		return nil, err
	}
	return gvar.New(s.values[key]), nil
}

// failingOnlineRedis 每条命令都返回同一个错误。
type failingOnlineRedis struct{ err error }

func (s failingOnlineRedis) Do(context.Context, string, ...any) (*gvar.Var, error) { return nil, s.err }

// recordingOnlineRedis 转发到真实 Redis 并记录命令名，用于确认在线会话操作没有扫描整个 Redis。
type recordingOnlineRedis struct {
	inner    onlineRedis
	commands []string
}

func (r *recordingOnlineRedis) Do(ctx context.Context, command string, args ...any) (*gvar.Var, error) {
	r.commands = append(r.commands, strings.ToUpper(command))
	return r.inner.Do(ctx, command, args...)
}

type fakeAdminSessionLogoutAuthority struct {
	databaseVersion int64
	sessions        map[string]bool
	matchErr        error
	advanceCalls    int
	cleanupAllCalls int
	cleanupOwnCalls int
}

func (a *fakeAdminSessionLogoutAuthority) adminSessionMatches(_ context.Context, _ string, _ int64, sessionId string) (bool, error) {
	if a.matchErr != nil {
		return false, a.matchErr
	}
	return a.sessions[sessionId], nil
}

func (a *fakeAdminSessionLogoutAuthority) advanceAdminSessionVersionIfCurrent(_ context.Context, _ string, _ int64, expectedVersion int64) (bool, error) {
	a.advanceCalls++
	if a.databaseVersion != expectedVersion {
		return false, nil
	}
	a.databaseVersion++
	return true, nil
}

func (a *fakeAdminSessionLogoutAuthority) cleanupAdminSessionMarker(_ context.Context, _ string, _ int64, sessionId string) {
	a.cleanupOwnCalls++
	delete(a.sessions, sessionId)
}

func (a *fakeAdminSessionLogoutAuthority) cleanupAllAdminSessions(_ context.Context, _ string, _ int64) {
	a.cleanupAllCalls++
	clear(a.sessions)
}

// onlineRedisFixture 在集成 Redis 上使用独立的租户编号，测试结束只删除自己写入的键。
type onlineRedisFixture struct {
	tenant string
	keys   map[string]bool
}

func newOnlineRedisFixture(t *testing.T) *onlineRedisFixture {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires the Redis integration service")
	}
	f := &onlineRedisFixture{tenant: fmt.Sprintf("r7c_online_%d", snowflake.GenID()), keys: map[string]bool{}}
	f.keys[onlineTenantIndexKey(f.tenant)] = true
	t.Cleanup(func() {
		keys := make([]string, 0, len(f.keys))
		for key := range f.keys {
			keys = append(keys, key)
		}
		if _, err := g.Redis().Del(context.Background(), keys...); err != nil {
			t.Errorf("clean up online session keys: %v", err)
		}
	})
	return f
}

// onlineFixtureTTLSeconds 是 onlineRedisFixture 保存会话时给的有效秒数。
const onlineFixtureTTLSeconds = 3600

// save 以指定登录时间保存一个会话，并登记需要清理的键。
func (f *onlineRedisFixture) save(t *testing.T, userId int64, sessionId string, single bool, at time.Time) {
	t.Helper()
	f.keys[onlineSessionKey(f.tenant, userId, sessionId)] = true
	f.keys[onlineUserIndexKey(f.tenant, userId)] = true
	data, _ := json.Marshal(onlineSession{UserId: userId, SessionId: sessionId, Username: fmt.Sprintf("user_%d", userId)})
	if err := saveOnlineSessionWithStore(context.Background(), onlineRedisStore(), f.tenant, userId, sessionId, string(data), onlineFixtureTTLSeconds, single, at); err != nil {
		t.Fatal(err)
	}
}

func (f *onlineRedisFixture) exists(t *testing.T, userId int64, sessionId string) bool {
	t.Helper()
	matched, err := matchOnlineSessionWithStore(context.Background(), g.Redis(), f.tenant, userId, sessionId)
	if err != nil {
		t.Fatal(err)
	}
	return matched
}

func (f *onlineRedisFixture) count(t *testing.T) int {
	t.Helper()
	count, err := countOnlineSessionsWithStore(context.Background(), onlineRedisStore(), f.tenant, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return count
}

func TestRemoveOnlineSessionsReturnsTheOriginalRedisError(t *testing.T) {
	ctx := context.Background()
	sentinel := errors.New("redis unavailable")
	if err := removeOnlineSessionsWithStore(ctx, failingOnlineRedis{err: sentinel}, "tenant-a", 1); err != sentinel {
		t.Fatalf("expected original error when removing all sessions, got %v", err)
	}
	if err := removeOnlineSessionMarkerWithStore(ctx, failingOnlineRedis{err: sentinel}, "tenant-a", 1, "session-a"); err != sentinel {
		t.Fatalf("expected original error when removing one session, got %v", err)
	}
	if _, err := countOnlineSessionsWithStore(ctx, failingOnlineRedis{err: sentinel}, "tenant-a", time.Now()); err != sentinel {
		t.Fatalf("expected original error when counting sessions, got %v", err)
	}
	if _, err := listOnlineSessionsWithStore(ctx, failingOnlineRedis{err: sentinel}, "tenant-a", time.Now()); err != sentinel {
		t.Fatalf("expected original error when listing sessions, got %v", err)
	}
}

func TestOnlineSessionMatchesSessionId(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		session := onlineSession{
			UserId:    1001,
			SessionId: "session-123",
		}

		t.Assert(onlineSessionMatches(session, "session-123"), true)
		t.Assert(onlineSessionMatches(session, "session-456"), false)
		t.Assert(onlineSessionMatches(session, ""), false)
	})
}

func TestOnlineSessionValueMatchesTheRequestedSession(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		current, err := json.Marshal(onlineSession{UserId: 1001, SessionId: "new-session"})
		t.AssertNil(err)

		t.Assert(onlineSessionValueMatches(string(current), "new-session"), true)
		t.Assert(onlineSessionValueMatches(string(current), "old-session"), false)
	})
}

func TestOnlineSessionRejectsStaleDatabaseVersionEvenWhenRedisEntryRemains(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		current, err := json.Marshal(onlineSession{UserId: 1001, SessionId: "session-123"})
		t.AssertNil(err)

		t.Assert(onlineSessionValueMatches(string(current), "session-123") && SessionVersionsMatch(7, 7), true)
		t.Assert(onlineSessionValueMatches(string(current), "session-123") && SessionVersionsMatch(8, 7), false)
		t.Assert(onlineSessionValueMatches(string(current), "session-123") && SessionVersionsMatch(0, 0), false)
	})
}

func TestLogoutWithStaleTokenDoesNotAdvanceDatabaseVersionOrRevokeNewSession(t *testing.T) {
	authority := &fakeAdminSessionLogoutAuthority{
		databaseVersion: 2,
		sessions: map[string]bool{
			"stale-session": true,
			"new-session":   true,
		},
	}

	err := logoutAdminSessionWithAuthority(
		context.Background(), authority, "tenant-a", 1001, "stale-session", 1,
	)
	if err != nil {
		t.Fatal(err)
	}
	if authority.databaseVersion != 2 {
		t.Fatalf("stale logout advanced database version to %d", authority.databaseVersion)
	}
	if authority.sessions["stale-session"] {
		t.Fatal("stale logout should best-effort remove only its own Redis marker")
	}
	if !authority.sessions["new-session"] || !SessionVersionsMatch(authority.databaseVersion, 2) {
		t.Fatal("stale logout invalidated the new session")
	}
	if authority.cleanupAllCalls != 0 || authority.cleanupOwnCalls != 1 {
		t.Fatalf("unexpected cleanup calls: all=%d own=%d", authority.cleanupAllCalls, authority.cleanupOwnCalls)
	}
}

func TestLogoutRedisReadErrorFailsClosedWithoutAdvancingOrCleaningSession(t *testing.T) {
	sentinel := errors.New("redis read failed")
	authority := &fakeAdminSessionLogoutAuthority{
		databaseVersion: 2,
		sessions:        map[string]bool{"current-session": true},
		matchErr:        sentinel,
	}

	err := logoutAdminSessionWithAuthority(
		context.Background(), authority, "tenant-a", 1001, "current-session", 2,
	)
	if !errors.Is(err, sentinel) {
		t.Fatalf("logout error = %v, want original Redis error", err)
	}
	if authority.advanceCalls != 0 || authority.cleanupAllCalls != 0 || authority.cleanupOwnCalls != 0 {
		t.Fatalf(
			"Redis read failure mutated session state: advance=%d cleanupAll=%d cleanupOwn=%d",
			authority.advanceCalls,
			authority.cleanupAllCalls,
			authority.cleanupOwnCalls,
		)
	}
	if authority.databaseVersion != 2 || !authority.sessions["current-session"] {
		t.Fatal("Redis read failure changed the current session")
	}
}

func TestLogoutSessionMatcherPropagatesRedisGetErrors(t *testing.T) {
	ctx := context.Background()
	tenantID := "tenant-a"
	userID := int64(1001)
	sessionID := "current-session"
	sentinel := errors.New("redis GET unavailable")

	failedKey := onlineSessionKey(tenantID, userID, sessionID)
	store := &fakeOnlineSessionReader{
		values:    map[string]string{},
		getErrors: map[string]error{failedKey: sentinel},
	}
	matched, err := matchOnlineSessionWithStore(ctx, store, tenantID, userID, sessionID)
	if matched || !errors.Is(err, sentinel) {
		t.Fatalf("failed key %s: matched=%t error=%v", failedKey, matched, err)
	}
}

func TestLogoutWithRevokedRedisMarkerIsIdempotentAndDoesNotAdvanceDatabaseVersion(t *testing.T) {
	authority := &fakeAdminSessionLogoutAuthority{
		databaseVersion: 2,
		sessions:        map[string]bool{"new-session": true},
	}

	err := logoutAdminSessionWithAuthority(
		context.Background(), authority, "tenant-a", 1001, "revoked-session", 2,
	)
	if err != nil {
		t.Fatal(err)
	}
	if authority.advanceCalls != 0 || authority.databaseVersion != 2 {
		t.Fatalf("revoked logout advanced database authority: calls=%d version=%d", authority.advanceCalls, authority.databaseVersion)
	}
	if !authority.sessions["new-session"] {
		t.Fatal("revoked logout removed the current session")
	}
}

func TestLogoutWithCurrentSessionAdvancesAuthorityBeforeClearingSessions(t *testing.T) {
	authority := &fakeAdminSessionLogoutAuthority{
		databaseVersion: 2,
		sessions:        map[string]bool{"current-session": true},
	}

	err := logoutAdminSessionWithAuthority(
		context.Background(), authority, "tenant-a", 1001, "current-session", 2,
	)
	if err != nil {
		t.Fatal(err)
	}
	if authority.databaseVersion != 3 || authority.cleanupAllCalls != 1 || len(authority.sessions) != 0 {
		t.Fatalf("current logout was not committed: version=%d cleanupAll=%d sessions=%v", authority.databaseVersion, authority.cleanupAllCalls, authority.sessions)
	}
}

// 旧会话登出只删除自己的会话键和索引成员，同账号的其他会话仍然有效、仍被统计。
func TestLogoutMarkerCleanupDeletesOnlyTheRequestedSession(t *testing.T) {
	f := newOnlineRedisFixture(t)
	now := time.Now()
	f.save(t, 1001, "stale-session", false, now)
	f.save(t, 1001, "new-session", false, now.Add(time.Millisecond))

	if err := removeOnlineSessionMarkerWithStore(context.Background(), onlineRedisStore(), f.tenant, 1001, "stale-session"); err != nil {
		t.Fatal(err)
	}
	if f.exists(t, 1001, "stale-session") {
		t.Fatal("stale per-session marker was not removed")
	}
	if !f.exists(t, 1001, "new-session") || f.count(t) != 1 {
		t.Fatalf("stale logout must keep the other session, count=%d", f.count(t))
	}
}

// 单会话模式撤销该账号此前的全部会话；之后的多会话登录保留已有会话。
func TestSaveOnlineSessionRevokesThePreviousSessionMode(t *testing.T) {
	f := newOnlineRedisFixture(t)
	now := time.Now()
	f.save(t, 1001, "multi-a", false, now)
	f.save(t, 1001, "multi-b", false, now.Add(time.Millisecond))
	if !f.exists(t, 1001, "multi-a") || !f.exists(t, 1001, "multi-b") || f.count(t) != 2 {
		t.Fatal("multi-session mode should preserve both sessions")
	}

	f.save(t, 1001, "single", true, now.Add(2*time.Millisecond))
	if f.exists(t, 1001, "multi-a") || f.exists(t, 1001, "multi-b") || !f.exists(t, 1001, "single") || f.count(t) != 1 {
		t.Fatal("switching to single-session mode must revoke every prior session")
	}

	f.save(t, 1001, "multi-c", false, now.Add(3*time.Millisecond))
	if !f.exists(t, 1001, "single") || !f.exists(t, 1001, "multi-c") || f.count(t) != 2 {
		t.Fatal("multi-session mode must preserve the existing session and add the new one")
	}
}

// 单账号会话数有上限：超出时淘汰最早登录的会话，被淘汰的会话立即失效、不再计入统计，其他账号不受影响。
func TestOnlineSessionsPerAccountEvictTheOldestLogin(t *testing.T) {
	f := newOnlineRedisFixture(t)
	start := time.Now()
	f.save(t, 2002, "other-account", false, start)
	for i := 0; i < onlineMaxSessionsPerUser+2; i++ {
		f.save(t, 1001, fmt.Sprintf("session-%02d", i), false, start.Add(time.Duration(i+1)*time.Millisecond))
	}
	for i := 0; i < 2; i++ {
		if f.exists(t, 1001, fmt.Sprintf("session-%02d", i)) {
			t.Fatalf("the oldest session session-%02d must be evicted", i)
		}
	}
	for i := 2; i < onlineMaxSessionsPerUser+2; i++ {
		if !f.exists(t, 1001, fmt.Sprintf("session-%02d", i)) {
			t.Fatalf("recent session session-%02d must stay valid", i)
		}
	}
	if !f.exists(t, 2002, "other-account") {
		t.Fatal("another account's session must not be evicted")
	}
	if got := f.count(t); got != onlineMaxSessionsPerUser+1 {
		t.Fatalf("online count must exclude evicted sessions, got %d", got)
	}
}

// 整号下线按账号索引删除全部会话，并从租户统计里移除；同租户其他账号不受影响。
func TestCleanupSessionRemovesEveryIndexedSession(t *testing.T) {
	f := newOnlineRedisFixture(t)
	now := time.Now()
	f.save(t, 1001, "a", false, now)
	f.save(t, 1001, "b", false, now.Add(time.Millisecond))
	f.save(t, 2002, "c", false, now)

	if err := removeOnlineSessionsWithStore(context.Background(), onlineRedisStore(), f.tenant, 1001); err != nil {
		t.Fatal(err)
	}
	if f.exists(t, 1001, "a") || f.exists(t, 1001, "b") || !f.exists(t, 2002, "c") || f.count(t) != 1 {
		t.Fatalf("removing an account's sessions must leave only other accounts, count=%d", f.count(t))
	}
}

// Redis 里有大量无关键时，统计、列表和清理只按索引定位，不扫描 Redis；到期成员在统计前清理。
func TestOnlineCountAndListUseIndexesWithoutScanningRedis(t *testing.T) {
	f := newOnlineRedisFixture(t)
	ctx := context.Background()
	unrelated := make([]string, 0, 2000)
	for i := 0; i < cap(unrelated); i++ {
		unrelated = append(unrelated, fmt.Sprintf("%s:unrelated:%d", f.tenant, i))
	}
	for start := 0; start < len(unrelated); start += 500 {
		args := make([]any, 0, 1000)
		for _, key := range unrelated[start : start+500] {
			args = append(args, key, "x")
			f.keys[key] = true
		}
		if _, err := g.Redis().Do(ctx, "MSET", args...); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	f.save(t, 1001, "a", false, now)
	f.save(t, 2002, "b", false, now)
	// 一个已经到期的索引成员：统计和列表都不能把它算进去。
	if _, err := g.Redis().Do(ctx, "ZADD", onlineTenantIndexKey(f.tenant), now.Add(-time.Minute).Unix(), "3003:expired"); err != nil {
		t.Fatal(err)
	}

	recorder := &recordingOnlineRedis{inner: g.Redis()}
	previous := onlineRedisStore
	onlineRedisStore = func() onlineRedis { return recorder }
	t.Cleanup(func() { onlineRedisStore = previous })

	if got := New().OnlineCount(ctx, f.tenant); got != 2 {
		t.Fatalf("online count = %d, want 2", got)
	}
	sessions, err := listOnlineSessionsWithStore(ctx, recorder, f.tenant, time.Now())
	if err != nil || len(sessions) != 2 {
		t.Fatalf("online list = %+v err=%v, want two sessions", sessions, err)
	}
	if err := New().CleanupSession(ctx, f.tenant, 1001); err != nil {
		t.Fatal(err)
	}
	if got := New().OnlineCount(ctx, f.tenant); got != 1 {
		t.Fatalf("online count after cleanup = %d, want 1", got)
	}
	for _, command := range recorder.commands {
		if command == "SCAN" || command == "KEYS" {
			t.Fatalf("online sessions must not scan Redis, commands=%v", recorder.commands)
		}
	}
	if len(recorder.commands) > 6 {
		t.Fatalf("online session operations must use a fixed number of commands, got %v", recorder.commands)
	}
}

// 在线用户列表只保留数据范围内账号的会话，隐藏用户名或姓名字段时不返回对应值。
func TestFilterOnlineItemsAppliesDataScopeAndFieldVisibility(t *testing.T) {
	items := []onlineSession{
		{UserId: 1, Username: "alice", RealName: "爱丽丝", Ip: "10.0.0.1"},
		{UserId: 2, Username: "bob", RealName: "鲍勃", Ip: "10.0.0.2"},
	}

	got := filterOnlineItems(items, []int64{1}, true, false)

	if len(got) != 1 || got[0].UserId != 1 || got[0].Username != "alice" || got[0].RealName != "" || got[0].Ip != "10.0.0.1" {
		t.Fatalf("unexpected filtered items: %+v", got)
	}
	if items[0].RealName != "爱丽丝" {
		t.Fatalf("filtering must not modify the original items")
	}
	if got := filterOnlineItems(items, []int64{1, 2}, false, true); len(got) != 2 || got[1].Username != "" || got[1].RealName != "鲍勃" {
		t.Fatalf("hidden usernames must be blanked: %+v", got)
	}
}

// redisMonitorTimeout 是等 MONITOR 连接和它推送命令的最长时间。
const redisMonitorTimeout = 10 * time.Second

// redisMonitor 用 MONITOR 收看集成 Redis 执行的每条命令，包括 Lua 脚本内部调用的命令（来源显示为 lua）。
// 客户端一侧只看得到 EVAL，脚本里有没有 SCAN、KEYS 只有服务端看得到。
type redisMonitor struct {
	conn   net.Conn
	reader *bufio.Reader
}

func startRedisMonitor(t *testing.T) *redisMonitor {
	t.Helper()
	conn, err := net.DialTimeout("tcp", os.Getenv(pgtest.RedisAddressEnv), redisMonitorTimeout)
	if err != nil {
		t.Fatalf("connect the Redis monitor: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.SetDeadline(time.Now().Add(redisMonitorTimeout)); err != nil {
		t.Fatal(err)
	}
	monitor := &redisMonitor{conn: conn, reader: bufio.NewReader(conn)}
	if _, err := conn.Write([]byte("*1\r\n$7\r\nMONITOR\r\n")); err != nil {
		t.Fatal(err)
	}
	if reply, err := monitor.reader.ReadString('\n'); err != nil || reply != "+OK\r\n" {
		t.Fatalf("start MONITOR: reply=%q err=%v", reply, err)
	}
	return monitor
}

// commandsMentioning 返回到此刻为止 Redis 执行过的、内容里带 marker 的命令行。集成 Redis 由各组测试共用，
// 只看带本测试租户编号的命令；读到自己发出的结束标记为止。
func (m *redisMonitor) commandsMentioning(t *testing.T, marker string) []string {
	t.Helper()
	end := fmt.Sprintf("monitor-end-%d", snowflake.GenID())
	if _, err := g.Redis().Do(context.Background(), "ECHO", end); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for {
		line, err := m.reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read MONITOR: %v", err)
		}
		if strings.Contains(line, end) {
			return lines
		}
		if strings.Contains(line, marker) {
			lines = append(lines, line)
		}
	}
}

// monitoredCommand 取出 MONITOR 一行里的命令名和来源：形如 +时间 [库 来源] "命令" "参数"...，脚本内部命令的来源是 lua。
func monitoredCommand(line string) (name string, fromScript bool) {
	source, rest, found := strings.Cut(line, "] \"")
	if !found {
		return "", false
	}
	name, _, _ = strings.Cut(rest, "\"")
	return strings.ToUpper(name), strings.HasSuffix(source, " lua")
}

// 读不到 Redis 时返回报错，不能当成会话已失效：否则 Redis 抖动一次，在线的人全部被退出登录。
func TestMatchSessionReportsRedisFailures(t *testing.T) {
	f := newOnlineRedisFixture(t)
	f.save(t, 1001, "live", false, time.Now())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if active, err := New().MatchSession(ctx, f.tenant, 1001, "live"); err == nil || active {
		t.Fatalf("active=%v err=%v, want the redis error", active, err)
	}
}

// 在线会话的保存（含单会话撤销和超出上限的淘汰）、校验、登出、整号下线、统计和列表都按账号、租户索引定位：
// Redis 服务端（包括 Lua 脚本内部）不执行 SCAN 或 KEYS。Redis 键很多时扫描会长时间阻塞整个 Redis，
// 会员会话缓存那套按模式扫描删除的办法不能用在后台在线会话上。
func TestOnlineSessionOperationsNeverScanRedis(t *testing.T) {
	f := newOnlineRedisFixture(t)
	ctx := context.Background()
	monitor := startRedisMonitor(t)
	start := time.Now()
	for i := 0; i <= onlineMaxSessionsPerUser; i++ {
		f.save(t, 1001, fmt.Sprintf("multi-%02d", i), false, start.Add(time.Duration(i)*time.Millisecond))
	}
	f.save(t, 1001, "single", true, start.Add(time.Second))
	f.save(t, 2002, "stale", false, start)
	f.save(t, 2002, "current", false, start.Add(time.Millisecond))
	if active, err := New().MatchSession(ctx, f.tenant, 1001, "single"); err != nil || !active {
		t.Fatalf("active=%v err=%v", active, err)
	}
	if err := New().RemoveStaleSession(ctx, f.tenant, 2002, "stale"); err != nil {
		t.Fatal(err)
	}
	New().OnlineCount(ctx, f.tenant)
	if _, err := listOnlineSessionsWithStore(ctx, onlineRedisStore(), f.tenant, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := New().CleanupSession(ctx, f.tenant, 1001); err != nil {
		t.Fatal(err)
	}

	scriptCommands := 0
	for _, line := range monitor.commandsMentioning(t, f.tenant) {
		name, fromScript := monitoredCommand(line)
		if name == "SCAN" || name == "KEYS" {
			t.Errorf("online sessions must be located through their indexes, Redis ran: %s", line)
		}
		if fromScript {
			scriptCommands++
		}
	}
	if scriptCommands == 0 {
		t.Fatal("MONITOR must show the commands run inside the online session scripts")
	}
}

// 会话键写入时就带上有效期（与登录给的时长一致），令牌过期后在线会话随之过期；不会留下永不过期的会话键。
func TestOnlineSessionKeyExpiresWithItsLogin(t *testing.T) {
	f := newOnlineRedisFixture(t)
	f.save(t, 1001, "session", false, time.Now())

	remaining, err := g.Redis().Do(context.Background(), "TTL", onlineSessionKey(f.tenant, 1001, "session"))
	if err != nil {
		t.Fatal(err)
	}
	if seconds := remaining.Int64(); seconds <= onlineFixtureTTLSeconds-60 || seconds > onlineFixtureTTLSeconds {
		t.Fatalf("the session key must expire with its login after %d seconds, TTL=%d", onlineFixtureTTLSeconds, seconds)
	}
}
