package service

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/lib/pq"

	"vogo/internal/consts"
)

func TestNormalizeMemberIdentity(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(normalizeMemberIdentity("  Alice "), "alice")
		t.Assert(normalizeMemberIdentity("13800138000"), "13800138000")
		t.Assert(isValidMemberIdentity(""), false)
		t.Assert(isValidMemberIdentity("alice"), true)
	})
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
		png := testMemberUploadFile(t, "avatar.png", append(
			[]byte("\x89PNG\r\n\x1a\n"),
			make([]byte, 32)...,
		))
		t.AssertNil(validateMemberAvatarUpload(png))
		t.Assert(png.Header.Get("Content-Type"), "image/png")

		fake := testMemberUploadFile(t, "avatar.png", []byte("not an image"))
		t.Assert(validateMemberAvatarUpload(fake) != nil, true)

		tooLarge := testMemberUploadFile(t, "avatar.jpg", make([]byte, memberAvatarMaxBytes+1))
		t.Assert(validateMemberAvatarUpload(tooLarge) != nil, true)
	})
}

func testMemberUploadFile(t *gtest.T, name string, content []byte) *multipart.FileHeader {
	body := bytes.NewBuffer(nil)
	w := multipart.NewWriter(body)
	part, err := w.CreateFormFile("file", name)
	t.AssertNil(err)
	_, err = part.Write(content)
	t.AssertNil(err)
	t.AssertNil(w.Close())

	req := httptest.NewRequest("POST", "/upload", body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	t.AssertNil(req.ParseMultipartForm(int64(len(content) + 1024)))
	return req.MultipartForm.File["file"][0]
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
			err:  gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "账号或密码错误"),
			want: "账号或密码错误",
		},
		{
			name: "internal database error",
			err:  errors.New("dial database.internal password=database-secret"),
			want: "登录失败",
		},
		{
			name: "coded database error",
			err:  gerror.NewCode(gcode.New(consts.CodeDbError, "", nil), "password=database-secret"),
			want: "登录失败",
		},
		{
			name: "unrelated parameter error",
			err:  gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "password=database-secret"),
			want: "登录失败",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := portalLoginAuditMessage(test.err); got != test.want {
				t.Fatalf("portalLoginAuditMessage() = %q, want %q", got, test.want)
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
