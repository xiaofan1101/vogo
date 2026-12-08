package captcha

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image/png"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/base/bizctx"
	"vogo/internal/consts"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

func TestRenderProducesDecodablePNGOfFixedSize(t *testing.T) {
	data, err := render("AB2YZ")
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("captcha must be a valid PNG: %v", err)
	}
	if bounds := img.Bounds(); bounds.Dx() != ImageWidth || bounds.Dy() != ImageHeight {
		t.Fatalf("captcha size = %dx%d, want %dx%d", bounds.Dx(), bounds.Dy(), ImageWidth, ImageHeight)
	}
}

func TestAlphabetHasGlyphsAndNoConfusableCharacters(t *testing.T) {
	for _, confusable := range "0O1IL" {
		if strings.ContainsRune(alphabet, confusable) {
			t.Fatalf("alphabet must not contain %q", confusable)
		}
	}
	for index := 0; index < len(alphabet); index++ {
		if _, ok := glyphs[alphabet[index]]; !ok {
			t.Fatalf("missing glyph for %q", alphabet[index])
		}
	}
	answer, err := randomAnswer()
	if err != nil || len(answer) != AnswerLength {
		t.Fatalf("answer=%q err=%v", answer, err)
	}
	for _, char := range answer {
		if !strings.ContainsRune(alphabet, char) {
			t.Fatalf("answer %q uses a character outside the alphabet", answer)
		}
	}
}

func TestVerifyRejectsMissingAndMalformedIDsWithoutRedis(t *testing.T) {
	ctx := context.Background()
	if code := gerror.Code(Verify(ctx, "  ", "ABCDE")).Code(); code != consts.CodeCaptchaRequired {
		t.Fatalf("missing captcha id code = %d, want captcha_required", code)
	}
	for _, id := range []string{"a:b", "../x", strings.Repeat("a", maxIDLength+1)} {
		if code := gerror.Code(Verify(ctx, id, "ABCDE")).Code(); code != consts.CodeCaptchaInvalid {
			t.Fatalf("malformed id %q code = %d, want captcha_invalid", id, code)
		}
	}
}

func requireRedis(t *testing.T) context.Context {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires the Redis integration service")
	}
	ip := fmt.Sprintf("10.%d.%d.%d", snowflake.GenID()%200+1, snowflake.GenID()%250+1, snowflake.GenID()%250+1)
	return bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: ip})
}

func TestIssueStoresOnlyAnswerHashAndImage(t *testing.T) {
	ctx := requireRedis(t)
	challenge, err := issueWithAnswer(ctx, "K7MPX")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(challenge.Image, imagePrefix) {
		t.Fatalf("image must be a PNG data URL, got prefix %q", challenge.Image[:min(len(challenge.Image), 30)])
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(challenge.Image, imagePrefix))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = png.Decode(bytes.NewReader(raw)); err != nil {
		t.Fatalf("issued image must decode: %v", err)
	}
	stored, err := g.Redis().Do(ctx, "GET", keyPrefix+challenge.ID)
	if err != nil {
		t.Fatal(err)
	}
	value := stored.String()
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(value) || strings.Contains(strings.ToUpper(value), "K7MPX") {
		t.Fatalf("Redis must hold only the SHA-256 hash of the answer, got %q", value)
	}
	ttl, err := g.Redis().Do(ctx, "TTL", keyPrefix+challenge.ID)
	if err != nil || ttl.Int() <= 0 || ttl.Int() > int(TTL.Seconds()) {
		t.Fatalf("captcha TTL = %v err=%v, want within %s", ttl, err, TTL)
	}
	_, _ = g.Redis().Do(ctx, "DEL", keyPrefix+challenge.ID)
}

func TestVerifyIsCaseInsensitiveAndSingleUse(t *testing.T) {
	ctx := requireRedis(t)
	challenge, err := issueWithAnswer(ctx, "K7MPX")
	if err != nil {
		t.Fatal(err)
	}
	if err = Verify(ctx, challenge.ID, " k7mpx "); err != nil {
		t.Fatalf("a correct answer in lower case must pass: %v", err)
	}
	if code := gerror.Code(Verify(ctx, challenge.ID, "K7MPX")).Code(); code != consts.CodeCaptchaInvalid {
		t.Fatalf("a used captcha must be rejected, got code %d", code)
	}
}

func TestWrongAnswerConsumesTheCaptcha(t *testing.T) {
	ctx := requireRedis(t)
	challenge, err := issueWithAnswer(ctx, "K7MPX")
	if err != nil {
		t.Fatal(err)
	}
	if code := gerror.Code(Verify(ctx, challenge.ID, "K7MPY")).Code(); code != consts.CodeCaptchaInvalid {
		t.Fatalf("a wrong answer must be rejected, got code %d", code)
	}
	if code := gerror.Code(Verify(ctx, challenge.ID, "K7MPX")).Code(); code != consts.CodeCaptchaInvalid {
		t.Fatalf("a captcha must not be usable after a wrong answer, got code %d", code)
	}
	empty, err := issueWithAnswer(ctx, "K7MPX")
	if err != nil {
		t.Fatal(err)
	}
	if code := gerror.Code(Verify(ctx, empty.ID, "")).Code(); code != consts.CodeCaptchaInvalid {
		t.Fatalf("an empty answer must be rejected, got code %d", code)
	}
	if exists, _ := g.Redis().Do(ctx, "EXISTS", keyPrefix+empty.ID); exists.Int() != 0 {
		t.Fatal("an empty answer must still consume the captcha")
	}
}

func TestExpiredCaptchaIsRejected(t *testing.T) {
	ctx := requireRedis(t)
	challenge, err := issueWithAnswer(ctx, "K7MPX")
	if err != nil {
		t.Fatal(err)
	}
	// 直接让键过期，模拟超过 2 分钟有效期。
	if _, err = g.Redis().Do(ctx, "PEXPIRE", keyPrefix+challenge.ID, 1); err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 50; attempt++ {
		exists, existsErr := g.Redis().Do(ctx, "EXISTS", keyPrefix+challenge.ID)
		if existsErr != nil {
			t.Fatal(existsErr)
		}
		if exists.Int() == 0 {
			break
		}
	}
	if code := gerror.Code(Verify(ctx, challenge.ID, "K7MPX")).Code(); code != consts.CodeCaptchaInvalid {
		t.Fatalf("an expired captcha must be rejected, got code %d", code)
	}
}

func TestIssueIsRateLimitedPerClientIP(t *testing.T) {
	ctx := requireRedis(t)
	var limited error
	for attempt := 0; attempt <= IssueLimitPerMinute; attempt++ {
		challenge, err := Issue(ctx)
		if err != nil {
			limited = err
			break
		}
		_, _ = g.Redis().Do(ctx, "DEL", keyPrefix+challenge.ID)
	}
	if limited == nil || gerror.Code(limited).Code() != consts.CodeTooManyRequests {
		t.Fatalf("issuing more than %d captchas a minute must be limited, got %v", IssueLimitPerMinute, limited)
	}
	other := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: "10.255.0." + fmt.Sprint(snowflake.GenID()%250+1)})
	challenge, err := Issue(other)
	if err != nil {
		t.Fatalf("another IP must not share the limit: %v", err)
	}
	_, _ = g.Redis().Do(ctx, "DEL", keyPrefix+challenge.ID)
}
