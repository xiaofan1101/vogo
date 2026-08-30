package service

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gredis"
	"github.com/gogf/gf/v2/test/gtest"
)

type fakeOnlineSessionStore struct {
	values  map[string]string
	delErr  error
	scanErr error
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

func TestUserSecurityMutationsPropagateSessionInvalidationErrors(t *testing.T) {
	source, err := os.ReadFile("user.go")
	if err != nil {
		t.Fatalf("read user.go: %v", err)
	}
	content := string(source)
	for _, message := range []string{
		"重置用户会话失败",
		"更新账号访问权限后清理会话失败",
		"删除用户会话失败",
		"禁用用户会话失败",
		"重置密码会话失败",
		"修改密码会话失效失败",
	} {
		if strings.Contains(content, message) {
			t.Fatalf("security-sensitive user mutation must propagate session invalidation errors instead of logging and succeeding: %q", message)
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
