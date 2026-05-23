package service

import (
	"encoding/json"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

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

func TestOnlineSessionValuesFallBackToCurrentSessionWhenLegacySessionIsStale(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		legacy, err := json.Marshal(onlineSession{UserId: 1001, SessionId: "old-session"})
		t.AssertNil(err)
		current, err := json.Marshal(onlineSession{UserId: 1001, SessionId: "new-session"})
		t.AssertNil(err)

		t.Assert(onlineSessionValuesMatch(string(legacy), string(current), "new-session"), true)
		t.Assert(onlineSessionValuesMatch(string(legacy), "", "new-session"), false)
	})
}
