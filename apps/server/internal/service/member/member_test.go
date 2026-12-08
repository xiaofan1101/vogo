package member

import (
	"errors"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/lib/pq"

	"vogo/internal/base/inputerror"
	"vogo/internal/consts"
	membermenu "vogo/internal/service/member/menuaccess"
	"vogo/internal/testutil/sourcecheck"
	"vogo/internal/testutil/uploadtest"
)

func TestNormalizeMemberIdentity(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(normalizeMemberIdentity("  Alice "), "alice")
		t.Assert(normalizeMemberIdentity("13800138000"), "13800138000")
		t.Assert(isValidMemberIdentity(""), false)
		t.Assert(isValidMemberIdentity("alice"), true)
	})
}

func TestValidateMemberStoredValues(t *testing.T) {
	for _, values := range [][2]int{{0, 1}, {1, 2}, {2, 1}} {
		if err := validateMemberStoredValues(values[0], values[1]); err != nil {
			t.Fatalf("gender/status %v should be valid: %v", values, err)
		}
	}
	for _, values := range [][2]int{{-1, 1}, {3, 1}, {0, 0}, {0, 3}} {
		if err := validateMemberStoredValues(values[0], values[1]); err == nil {
			t.Fatalf("gender/status %v should be rejected", values)
		}
	}
}

func TestValidateMemberLevelValues(t *testing.T) {
	for _, values := range []struct {
		pointsMin int64
		discount  float64
		status    int
	}{{0, 0, 1}, {100, 0.88, 2}, {1000, 1, 1}} {
		if err := validateMemberLevelValues(values.pointsMin, values.discount, values.status); err != nil {
			t.Fatalf("level values %+v should be valid: %v", values, err)
		}
	}
	for _, values := range []struct {
		pointsMin int64
		discount  float64
		status    int
	}{{-1, 1, 1}, {0, -0.01, 1}, {0, 1.01, 1}, {0, 1, 0}} {
		if err := validateMemberLevelValues(values.pointsMin, values.discount, values.status); err == nil {
			t.Fatalf("level values %+v should be rejected", values)
		}
	}
}

func TestMemberStrongReferencesUseExplicitTransactionsAndLocks(t *testing.T) {
	memberSource, err := os.ReadFile("member.go")
	if err != nil {
		t.Fatal(err)
	}
	levelValidator := sourcecheck.FunctionBody(t, string(memberSource), "validateMemberLevel")
	for _, expected := range []string{"TX(tx)", "LockUpdate()"} {
		if !strings.Contains(levelValidator, expected) {
			t.Fatalf("member level validation must use and lock through the caller transaction; missing %q", expected)
		}
	}
	levelDelete := sourcecheck.MethodBody(t, string(memberSource), "LevelDelete")
	for _, expected := range []string{"WithTenantContext", "LockUpdate()", "TenantMember"} {
		if !strings.Contains(levelDelete, expected) {
			t.Fatalf("member level delete must lock the level and reject active members; missing %q", expected)
		}
	}

	operationSource, err := os.ReadFile("member_operations.go")
	if err != nil {
		t.Fatal(err)
	}
	lockContract := map[string]string{
		"GroupSave":     "LockUpdate()",
		"GroupDelete":   "LockUpdate()",
		"SetGroup":      "validateMemberGroup",
		"MenuSave":      "LockUpdate()",
		"MenuDelete":    "LockUpdate()",
		"AdjustBalance": "LockUpdate()",
	}
	for method, expectedLock := range lockContract {
		body := sourcecheck.MethodBody(t, string(operationSource), method)
		if !strings.Contains(body, expectedLock) {
			t.Fatalf("%s must lock strong-reference parents before checking or writing", method)
		}
		if strings.Contains(body, "CheckCreatorDataScopeAccess(ctx") {
			t.Fatalf("%s must not escape its transaction for data-scope checks", method)
		}
	}
}

func TestGenerateMemberUserIDUsesTenLowercaseLettersAndDigits(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		format := regexp.MustCompile(`^[a-z0-9]{10}$`)
		for range 100 {
			userID, err := generateMemberUserID()
			t.AssertNil(err)
			t.Assert(format.MatchString(userID), true)
			t.Assert(regexp.MustCompile(`[a-z]`).MatchString(userID), true)
			t.Assert(regexp.MustCompile(`[0-9]`).MatchString(userID), true)
		}
	})
}

func TestInsertMemberWithGeneratedUserIDRetriesOnlyIDConflicts(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		generated := []string{"member0001", "member0002"}
		generateIndex := 0
		inserted := make([]string, 0, 2)
		userID, err := insertMemberWithGeneratedUserID(func() (string, error) {
			value := generated[generateIndex]
			generateIndex++
			return value, nil
		}, func(value string) error {
			inserted = append(inserted, value)
			if len(inserted) == 1 {
				return &pq.Error{Code: "23505", Constraint: "uk_tenant_member_user_id"}
			}
			return nil
		})
		t.AssertNil(err)
		t.Assert(userID, "member0002")
		t.Assert(inserted, generated)

		expected := errors.New("username conflict")
		_, err = insertMemberWithGeneratedUserID(func() (string, error) {
			return "member0003", nil
		}, func(string) error {
			return expected
		})
		t.Assert(errors.Is(err, expected), true)

		attempts := 0
		_, err = insertMemberWithGeneratedUserID(func() (string, error) {
			attempts++
			return "member0004", nil
		}, func(string) error {
			return &pq.Error{Code: "23505", Constraint: "uk_tenant_member_user_id"}
		})
		t.Assert(err != nil, true)
		t.Assert(attempts, memberUserIDGenerationRetries)
	})
}

func TestMemberBirthdayNormalization(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {

		birthday, err := parseMemberBirthday("2020-02-29")
		t.AssertNil(err)
		t.Assert(birthday.Format("Y-m-d"), "2020-02-29")
		birthday, err = parseMemberBirthday("")
		t.AssertNil(err)
		t.Assert(birthday == nil, true)
		_, err = parseMemberBirthday("2020-02-30")
		t.Assert(err != nil, true)
	})
}

func TestValidateMemberAvatarUpload(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		png := uploadtest.File(t, "avatar.png", append(
			[]byte("\x89PNG\r\n\x1a\n"),
			make([]byte, 32)...,
		))
		t.AssertNil(validateMemberAvatarUpload(png))
		t.Assert(png.Header.Get("Content-Type"), "image/png")

		fake := uploadtest.File(t, "avatar.png", []byte("not an image"))
		t.Assert(validateMemberAvatarUpload(fake) != nil, true)

		tooLarge := uploadtest.File(t, "avatar.jpg", make([]byte, memberAvatarMaxBytes+1))
		t.Assert(validateMemberAvatarUpload(tooLarge) != nil, true)
	})
}

func TestMemberUserIDConflictRecognition(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isMemberUserIDConflict(nil), false)
		t.Assert(isMemberUserIDConflict(&pq.Error{
			Code:       "23505",
			Constraint: "uk_tenant_member_user_id",
		}), true)
		t.Assert(isMemberUserIDConflict(&pq.Error{
			Code:       "23505",
			Constraint: "uk_tenant_member_username",
		}), false)
	})
}

func TestMemberAdjustPointsUpdateSQLDoesNotUseReturning(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sql := memberAdjustPointsUpdateSQL()
		upper := strings.ToUpper(sql)

		t.Assert(strings.Contains(upper, "UPDATE TENANT_MEMBER"), true)
		t.Assert(strings.Contains(upper, "POINTS = POINTS + $1"), true)
		t.Assert(strings.Contains(upper, "RETURNING"), false)
		t.Assert(strings.Contains(upper, "LIMIT"), false)
	})
}

func TestPortalLoginAuditMessageOnlyKeepsSafeBusinessErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "safe password error",
			err:  inputerror.New(consts.CodePasswordWrong, portalLoginFailureKey),
			want: portalLoginFailureKey,
		},
		{
			name: "uncoded password error",
			err:  gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "password=database-secret"),
			want: "member.login_failed",
		},
		{
			name: "internal database error",
			err:  errors.New("dial database.internal password=database-secret"),
			want: "member.login_failed",
		},
		{
			name: "coded database error",
			err:  gerror.NewCode(gcode.New(consts.CodeDbError, "", nil), "password=database-secret"),
			want: "member.login_failed",
		},
		{
			name: "unrelated parameter error",
			err:  gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "password=database-secret"),
			want: "member.login_failed",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := portalLoginAuditKey(test.err); got != test.want {
				t.Fatalf("portalLoginAuditKey() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestPortalMemberInsertUsesTargetedConflictHandling(t *testing.T) {
	upper := strings.ToUpper(portalMemberInsertSQL)
	if !strings.Contains(upper, "ON CONFLICT (TENANT_ID,USER_ID) DO NOTHING") {
		t.Fatalf("portal insert must retry only generated user-id conflicts: %s", portalMemberInsertSQL)
	}
}

func TestValidateMemberMenuPath(t *testing.T) {
	for _, path := range []string{"/profile", "/balance/logs"} {
		if err := membermenu.ValidateMemberMenuPath(path, false); err != nil {
			t.Fatalf("internal path %q must pass: %v", path, err)
		}
	}
	for _, path := range []string{"//evil.example/path", "javascript:alert(1)", "/bad\npath"} {
		if err := membermenu.ValidateMemberMenuPath(path, false); err == nil {
			t.Fatalf("unsafe internal path %q must be rejected", path)
		}
	}
	if err := membermenu.ValidateMemberMenuPath("https://docs.example.com/start", true); err != nil {
		t.Fatalf("safe HTTPS external link must pass: %v", err)
	}
	for _, path := range []string{"http://docs.example.com", "https://user:pass@docs.example.com", "javascript:alert(1)"} {
		if err := membermenu.ValidateMemberMenuPath(path, true); err == nil {
			t.Fatalf("unsafe external path %q must be rejected", path)
		}
	}
}

func TestNormalizeMemberNoticeTarget(t *testing.T) {
	targetType, ids, err := normalizeMemberNoticeTarget(" ALL ", []int64{1, 2})
	if err != nil || targetType != "all" || len(ids) != 0 {
		t.Fatalf("all target must ignore explicit ids: type=%q ids=%v err=%v", targetType, ids, err)
	}
	targetType, ids, err = normalizeMemberNoticeTarget("groups", []int64{3, 3, 4})
	if err != nil || targetType != "groups" || len(ids) != 2 {
		t.Fatalf("group targets must be deduplicated: type=%q ids=%v err=%v", targetType, ids, err)
	}
	if _, _, err = normalizeMemberNoticeTarget("members", nil); err == nil {
		t.Fatal("explicit target type without ids must be rejected")
	}
}

func TestAddNonnegativeMemberAmountRejectsUnderflowAndOverflow(t *testing.T) {
	if got, err := addNonnegativeMemberAmount(100, -40, memberBalanceKeys); err != nil || got != 60 {
		t.Fatalf("valid member amount change=(%d,%v)", got, err)
	}
	if _, err := addNonnegativeMemberAmount(10, -11, memberBalanceKeys); err == nil {
		t.Fatal("member amount must not become negative")
	}
	if _, err := addNonnegativeMemberAmount(math.MaxInt64, 1, memberBalanceKeys); err == nil {
		t.Fatal("member amount overflow must be rejected")
	}
	if _, err := addNonnegativeMemberAmount(0, math.MinInt64, memberBalanceKeys); err == nil {
		t.Fatal("minimum int64 debit must be rejected without wrapping")
	}
}

// hasErrorKey 判断报错是否是按指定编码创建的。
func hasErrorKey(err error, key string) bool {
	message, ok := inputerror.Message(err)
	return ok && message.Key == key
}
