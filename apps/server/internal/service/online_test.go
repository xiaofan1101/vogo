package service

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gredis"
	"github.com/gogf/gf/v2/test/gtest"
)

type fakeOnlineSessionStore struct {
	values    map[string]string
	getErrors map[string]error
	delErr    error
	scanErr   error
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

func (s *fakeOnlineSessionStore) Del(_ context.Context, keys ...string) (int64, error) {
	if s.delErr != nil {
		return 0, s.delErr
	}
	var deleted int64
	for _, key := range keys {
		if _, ok := s.values[key]; ok {
			delete(s.values, key)
			deleted++
		}
	}
	return deleted, nil
}

func (s *fakeOnlineSessionStore) Scan(_ context.Context, _ uint64, option ...gredis.ScanOption) (uint64, []string, error) {
	if s.scanErr != nil {
		return 0, nil, s.scanErr
	}
	match := ""
	if len(option) > 0 {
		match = strings.TrimSuffix(option[0].Match, "*")
	}
	keys := make([]string, 0, len(s.values))
	for key := range s.values {
		if strings.HasPrefix(key, match) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return 0, keys, nil
}

func TestRemoveOnlineSessionsReturnsTheOriginalRedisError(t *testing.T) {
	ctx := context.Background()
	sentinel := errors.New("redis unavailable")

	if err := removeOnlineSessionsWithStore(ctx, &fakeOnlineSessionStore{
		values: map[string]string{},
		delErr: sentinel,
	}, "tenant-a", 1); err != sentinel {
		t.Fatalf("expected original delete error, got %v", err)
	}
	if err := removeOnlineSessionsWithStore(ctx, &fakeOnlineSessionStore{
		values:  map[string]string{},
		scanErr: sentinel,
	}, "tenant-a", 1); err != sentinel {
		t.Fatalf("expected original scan error, got %v", err)
	}
}

func (s *fakeOnlineSessionStore) SetEX(_ context.Context, key string, value any, _ int64) error {
	s.values[key] = value.(string)
	return nil
}

func (s *fakeOnlineSessionStore) Get(_ context.Context, key string) (*gvar.Var, error) {
	if err := s.getErrors[key]; err != nil {
		return nil, err
	}
	return gvar.New(s.values[key]), nil
}

func (s *fakeOnlineSessionStore) Do(_ context.Context, command string, args ...any) (*gvar.Var, error) {
	if command != "EVAL" || len(args) != 4 {
		return gvar.New(0), nil
	}
	key, _ := args[2].(string)
	sessionId, _ := args[3].(string)
	if onlineSessionValueMatches(s.values[key], sessionId) {
		delete(s.values, key)
		return gvar.New(1), nil
	}
	return gvar.New(0), nil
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

func TestOnlineSessionPersistenceUsesAtomicTTLAndPropagatesDeleteErrors(t *testing.T) {
	source, err := os.ReadFile("online.go")
	if err != nil {
		t.Fatalf("read online.go: %v", err)
	}
	content := string(source)
	if !strings.Contains(content, "store.SetEX(ctx, key, data, ttl)") {
		t.Fatal("online sessions must be persisted atomically with their TTL")
	}
	if strings.Contains(content, ".Set(ctx, key") || strings.Contains(content, ".Expire(ctx, key") {
		t.Fatal("online session persistence must not split SET and EXPIRE")
	}
	if strings.Contains(content, "_, _ = g.Redis().Del(ctx, key)") {
		t.Fatal("session deletion errors must be propagated")
	}
}

func TestRemoveSessionAdvancesDatabaseAuthorityBeforeRedisCleanup(t *testing.T) {
	source, err := os.ReadFile("online.go")
	if err != nil {
		t.Fatalf("read online.go: %v", err)
	}
	content := string(source)
	start := strings.Index(content, "func (s *sOnline) RemoveSession")
	if start < 0 {
		t.Fatal("online session revocation method not found")
	}
	end := strings.Index(content[start:], "func (s *sOnline) CleanupSession")
	if end < 0 {
		t.Fatal("online session revocation methods not found")
	}
	body := content[start : start+end]
	versionIndex := strings.Index(body, "advanceAdminSessionVersion")
	cleanupIndex := strings.Index(body, "cleanupAdminSessionCache")
	if versionIndex < 0 || cleanupIndex < 0 || versionIndex > cleanupIndex {
		t.Fatal("session revocation must commit the database authority before best-effort Redis cleanup")
	}
}

func TestUserSecurityMutationsUseDatabaseAuthorityBeforeBestEffortRedisCleanup(t *testing.T) {
	source, err := os.ReadFile("user.go")
	if err != nil {
		t.Fatalf("read user.go: %v", err)
	}
	content := string(source)
	for _, fragment := range []string{"bumpAdminSessionVersionTx", "cleanupAdminSessionCache"} {
		if !strings.Contains(content, fragment) {
			t.Fatalf("security-sensitive user mutation missing %q", fragment)
		}
	}
}

func TestOnlineSessionValuesPreferTheSingleSessionMarker(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		legacy, err := json.Marshal(onlineSession{UserId: 1001, SessionId: "old-session"})
		t.AssertNil(err)
		current, err := json.Marshal(onlineSession{UserId: 1001, SessionId: "new-session"})
		t.AssertNil(err)

		t.Assert(onlineSessionValuesMatch(string(legacy), string(current), "new-session"), false)
		t.Assert(onlineSessionValuesMatch(string(legacy), "", "new-session"), false)
		t.Assert(onlineSessionValuesMatch("", string(current), "new-session"), true)
	})
}

func TestOnlineSessionRejectsStaleDatabaseVersionEvenWhenRedisEntryRemains(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		current, err := json.Marshal(onlineSession{UserId: 1001, SessionId: "session-123"})
		t.AssertNil(err)

		t.Assert(onlineSessionValuesMatch("", string(current), "session-123") && SessionVersionsMatch(7, 7), true)
		t.Assert(onlineSessionValuesMatch("", string(current), "session-123") && SessionVersionsMatch(8, 7), false)
		t.Assert(onlineSessionValuesMatch("", string(current), "session-123") && SessionVersionsMatch(0, 0), false)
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

	for _, failedKey := range []string{
		onlineKey(tenantID, userID),
		onlineSessionKey(tenantID, userID, sessionID),
	} {
		store := &fakeOnlineSessionStore{
			values:    map[string]string{},
			getErrors: map[string]error{failedKey: sentinel},
		}
		matched, err := matchOnlineSessionWithStore(ctx, store, tenantID, userID, sessionID)
		if matched || !errors.Is(err, sentinel) {
			t.Fatalf("failed key %s: matched=%t error=%v", failedKey, matched, err)
		}
	}
}

func TestLogoutSessionVersionAdvanceUsesTokenVersionCompareAndSwap(t *testing.T) {
	source, err := os.ReadFile("session_version.go")
	if err != nil {
		t.Fatal(err)
	}
	content := string(source)
	start := strings.Index(content, "func bumpAdminSessionVersionIfCurrentTx")
	if start < 0 {
		t.Fatal("conditional admin session version update is missing")
	}
	body := content[start:]
	for _, fragment := range []string{"AND version = $4", "RowsAffected()", "return affected == 1"} {
		if !strings.Contains(body, fragment) {
			t.Fatalf("conditional admin session version update missing %q", fragment)
		}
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

func TestStaleLogoutMarkerCleanupCannotDeleteNewSingleSession(t *testing.T) {
	ctx := context.Background()
	store := &fakeOnlineSessionStore{values: map[string]string{}}
	tenantID := "tenant-a"
	userID := int64(1001)
	legacyKey := onlineKey(tenantID, userID)
	staleKey := onlineSessionKey(tenantID, userID, "stale-session")
	newSession, _ := json.Marshal(onlineSession{UserId: userID, SessionId: "new-session"})
	staleSession, _ := json.Marshal(onlineSession{UserId: userID, SessionId: "stale-session"})
	store.values[legacyKey] = string(newSession)
	store.values[staleKey] = string(staleSession)

	if err := removeOnlineSessionMarkerWithStore(ctx, store, tenantID, userID, "stale-session"); err != nil {
		t.Fatal(err)
	}
	if _, exists := store.values[staleKey]; exists {
		t.Fatal("stale per-session marker was not removed")
	}
	if store.values[legacyKey] != string(newSession) {
		t.Fatal("stale logout removed the new single-session marker")
	}

	store.values[legacyKey] = string(staleSession)
	if err := removeOnlineSessionMarkerWithStore(ctx, store, tenantID, userID, "stale-session"); err != nil {
		t.Fatal(err)
	}
	if _, exists := store.values[legacyKey]; exists {
		t.Fatal("matching stale single-session marker was not removed")
	}
}

func TestParseOnlineScanPageSupportsRedisStringSlices(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		cursor, keys, ok := parseOnlineScanPage([]interface{}{
			"17",
			[]string{"online:default:1:session-a", "online:default:1:session-b"},
		})

		t.Assert(ok, true)
		t.Assert(cursor, uint64(17))
		t.Assert(keys, []string{"online:default:1:session-a", "online:default:1:session-b"})
	})
}

func TestSaveOnlineSessionRevokesThePreviousSessionMode(t *testing.T) {
	ctx := context.Background()
	store := &fakeOnlineSessionStore{values: map[string]string{}}
	tenantID := "tenant-a"
	userID := int64(1001)

	multiA, _ := json.Marshal(onlineSession{UserId: userID, SessionId: "multi-a"})
	multiB, _ := json.Marshal(onlineSession{UserId: userID, SessionId: "multi-b"})
	single, _ := json.Marshal(onlineSession{UserId: userID, SessionId: "single"})
	multiC, _ := json.Marshal(onlineSession{UserId: userID, SessionId: "multi-c"})

	if err := saveOnlineSessionWithStore(ctx, store, tenantID, userID, "multi-a", string(multiA), 3600, false); err != nil {
		t.Fatal(err)
	}
	if err := saveOnlineSessionWithStore(ctx, store, tenantID, userID, "multi-b", string(multiB), 3600, false); err != nil {
		t.Fatal(err)
	}
	if len(store.values) != 2 {
		t.Fatalf("multi-session mode should preserve both sessions, got %#v", store.values)
	}

	if err := saveOnlineSessionWithStore(ctx, store, tenantID, userID, "single", string(single), 3600, true); err != nil {
		t.Fatal(err)
	}
	if len(store.values) != 1 || store.values[onlineKey(tenantID, userID)] != string(single) {
		t.Fatalf("switching to single-session mode must revoke every prior session, got %#v", store.values)
	}
	if onlineSessionValuesMatch(string(single), string(multiB), "multi-b") {
		t.Fatal("a stale per-session token must not override the current single session")
	}

	if err := saveOnlineSessionWithStore(ctx, store, tenantID, userID, "multi-c", string(multiC), 3600, false); err != nil {
		t.Fatal(err)
	}
	if len(store.values) != 1 || store.values[onlineSessionKey(tenantID, userID, "multi-c")] != string(multiC) {
		t.Fatalf("switching back to multi-session mode must revoke the legacy single-session key, got %#v", store.values)
	}
}
