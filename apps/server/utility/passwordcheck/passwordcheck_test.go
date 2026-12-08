package passwordcheck

import (
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestMatchesAcceptsOnlyTheRightPassword(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("Right-9274!"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	if !Matches(string(hash), "Right-9274!") || Matches(string(hash), "wrong") || Matches("", "Right-9274!") {
		t.Fatal("only the stored password may match")
	}
}

// 账号不存在或没有本地密码时也要花同样的 bcrypt 时间，否则响应时间会暴露账号是否存在。
func TestMatchesSpendsBcryptTimeWithoutAStoredHash(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("Right-9274!"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	Matches("", "warm-up")
	started := time.Now()
	Matches(string(hash), "wrong")
	real := time.Since(started)
	started = time.Now()
	Matches("", "wrong")
	missing := time.Since(started)
	if missing < real/2 {
		t.Fatalf("a missing account must cost about the same as a real check: missing=%s real=%s", missing, real)
	}
}
