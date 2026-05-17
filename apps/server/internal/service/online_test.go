package service

import (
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
