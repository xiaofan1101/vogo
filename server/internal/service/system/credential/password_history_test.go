package credential

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func testPasswordHash(t *testing.T, password string) string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return string(hash)
}

// 历史密码检查 N 个：当前密码加之前的 N-1 个，新密码与其中任何一个相同都拒绝；第 N+1 个以前的可以再用。
func TestCheckPasswordNotReusedCountsTheCurrentPassword(t *testing.T) {
	current := testPasswordHash(t, "Current-Pass-1!")
	history := []string{testPasswordHash(t, "Older-Pass-2!"), testPasswordHash(t, "Older-Pass-3!"), testPasswordHash(t, "Older-Pass-4!"), testPasswordHash(t, "Older-Pass-5!")}
	for password, rejected := range map[string]bool{
		"Current-Pass-1!": true,
		"Older-Pass-2!":   true,
		"Older-Pass-4!":   true,
		"Older-Pass-5!":   false,
		"Brand-New-6!":    false,
	} {
		err := CheckPasswordNotReused(password, current, history, 4)
		if (err != nil) != rejected {
			t.Errorf("password %q with 4 checked: err=%v, want rejected=%v", password, err, rejected)
		}
	}
	if err := CheckPasswordNotReused("Current-Pass-1!", current, history, 0); err != nil {
		t.Fatalf("0 must turn the check off, got %v", err)
	}
	if err := CheckPasswordNotReused("Older-Pass-2!", current, history, 1); err != nil {
		t.Fatalf("1 must only check the current password, got %v", err)
	}
}

// 换密码后把当前密码放到历史最前面，只保留 N-1 个；N 为 0 或 1 时不保留历史。
func TestNextPasswordHistoryKeepsOnlyWhatTheCheckNeeds(t *testing.T) {
	history := []string{"h2", "h3", "h4"}
	if got := NextPasswordHistory("h1", history, 4); len(got) != 3 || got[0] != "h1" || got[2] != "h3" {
		t.Fatalf("history with 4 checked = %v", got)
	}
	if got := NextPasswordHistory("h1", history, 1); len(got) != 0 {
		t.Fatalf("history with 1 checked must be empty, got %v", got)
	}
	if got := NextPasswordHistory("", history, 4); len(got) != 3 || got[0] != "h2" {
		t.Fatalf("an account without a password must not add an empty entry, got %v", got)
	}
	if history[0] != "h2" {
		t.Fatal("the stored history must not be modified in place")
	}
}
