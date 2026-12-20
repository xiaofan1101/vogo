package captcha

import (
	"context"
	"errors"
	"testing"

	captchaservice "vogo/internal/library/captcha"
)

func TestIssueMapsChallengeToResponse(t *testing.T) {
	previous := issueCaptcha
	t.Cleanup(func() { issueCaptcha = previous })
	issueCaptcha = func(context.Context) (captchaservice.Challenge, error) {
		return captchaservice.Challenge{ID: "id-1", Image: "data:image/png;base64,AAAA"}, nil
	}
	res, err := NewV1().Captcha(context.Background(), nil)
	if err != nil || res.CaptchaId != "id-1" || res.Image != "data:image/png;base64,AAAA" {
		t.Fatalf("Issue() = %#v, %v", res, err)
	}
	failure := errors.New("rate limited")
	issueCaptcha = func(context.Context) (captchaservice.Challenge, error) { return captchaservice.Challenge{}, failure }
	if _, err = NewV1().Captcha(context.Background(), nil); !errors.Is(err, failure) {
		t.Fatalf("Issue() must pass errors through, got %v", err)
	}
}
