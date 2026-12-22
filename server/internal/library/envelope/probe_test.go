package envelope

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/kms"
)

func TestProbeDetectsMissingFileWithoutChangingWarmCaches(t *testing.T) {
	ctx := t.Context()
	settings, _ := localSettings(t)
	encoded, fp, err := GenerateLocalKey()
	if err != nil {
		t.Fatal(err)
	}
	path, err := SaveLocalKey(encoded, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(path); ResetCaches(); ReloadLocalKeys(ctx) })
	settings.Current.Fingerprint = fp
	useSettings(t, settings)
	settings.SigningKey, err = NewSigningKey(ctx, settings)
	if err != nil {
		t.Fatal(err)
	}
	SetLoader(func(context.Context) (Settings, error) { return settings, nil })
	root, err := SigningKey(ctx, "test")
	if err != nil {
		t.Fatal(err)
	}
	if p := Probe(ctx); p.Status != "ok" {
		t.Fatal(p)
	}
	key := store.current[settings.Current.ref()]
	uses := key.uses
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if !Configured(ctx) {
		t.Fatal("configuration should still be present")
	}
	p := Probe(ctx)
	if p.Status != "fail" || p.Check != "wrap" || p.Reason != "key_file_missing" || p.Ref != settings.Current.Ref().String() {
		t.Fatalf("lost file: %+v", p)
	}
	if key != store.current[settings.Current.ref()] || key.uses != uses || !HasLocalKey(ctx, fp) {
		t.Fatal("probe changed shared state")
	}
	if got, err := SigningKey(ctx, "test"); err != nil || !bytes.Equal(got, root) {
		t.Fatal("warm signing key changed")
	}
	if err = os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if p = Probe(ctx); p.Reason != "fingerprint_mismatch" {
		t.Fatal(p)
	}
	if err = os.WriteFile(path, []byte(encoded), 0600); err != nil {
		t.Fatal(err)
	}
	settings.SigningKey = "invalid"
	if p = Probe(ctx); p.Reason != "signing_unreadable" {
		t.Fatal(p)
	}
	settings.SigningKey, err = NewSigningKey(ctx, settings)
	if err != nil {
		t.Fatal(err)
	}
	if p = Probe(ctx); p.Reason != "signing_mismatch" {
		t.Fatal(p)
	}
}

func TestProbeKMSBypassesWarmKeysAndTimesOut(t *testing.T) {
	ctx := t.Context()
	prevE, prevD := kmsEncrypt, kmsDecrypt
	t.Cleanup(func() { kmsEncrypt, kmsDecrypt = prevE, prevD; ResetCaches() })
	calls := 0
	kmsEncrypt = func(_ context.Context, _ kms.Config, v []byte) ([]byte, error) { calls++; return bytes.Clone(v), nil }
	kmsDecrypt = func(_ context.Context, _ kms.Config, v []byte) ([]byte, error) { calls++; return bytes.Clone(v), nil }
	settings := Settings{Current: &MasterKeyConfig{Mode: ModeKMS, Provider: "aws", Region: "us-east-1", KeyID: "test"}}
	useSettings(t, settings)
	var err error
	settings.SigningKey, err = NewSigningKey(ctx, settings)
	if err != nil {
		t.Fatal(err)
	}
	SetLoader(func(context.Context) (Settings, error) { return settings, nil })
	if _, err = SigningKey(ctx, "test"); err != nil {
		t.Fatal(err)
	}
	calls = 0
	if p := Probe(ctx); p.Status != "ok" || calls != 3 {
		t.Fatalf("%+v calls=%d", p, calls)
	}
	kmsDecrypt = func(context.Context, kms.Config, []byte) ([]byte, error) {
		return nil, errors.New("AccessDeniedException")
	}
	if p := Probe(ctx); p.Check != "unwrap" || p.Reason != "kms_denied" {
		t.Fatal(p)
	}
	finished := make(chan struct{})
	kmsDecrypt = func(ctx context.Context, _ kms.Config, _ []byte) ([]byte, error) {
		defer close(finished)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	p := Probe(short)
	// 调用方可以先于已取消的 SDK 返回。等假服务退出后才能复原测试替身。
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("KMS call was not cancelled")
	}
	if p.Check != "unwrap" || p.Reason != "kms_timeout" {
		t.Fatal(p)
	}
}

func TestProbeConfig(t *testing.T) {
	useSettings(t, DefaultSettings())
	if p := Probe(t.Context()); p.Status != "unconfigured" {
		t.Fatal(p)
	}
	SetLoader(func(context.Context) (Settings, error) { return Settings{}, errors.New("unreadable") })
	if p := Probe(t.Context()); p.Reason != "config_unreadable" || p.Check != "config" {
		t.Fatal(p)
	}
}

func TestProbeStopsWaitingForUnresponsiveLoader(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	release := make(chan struct{})
	defer close(release)
	started := time.Now()
	p, _ := ProbeWithLoader(ctx, func(context.Context) (Settings, error) {
		select {
		case <-release:
		case <-time.After(2 * time.Second):
		}
		return Settings{}, nil
	})
	if time.Since(started) > time.Second || p.Status != ProbeFail || p.Check != "config" || p.Reason != "kms_timeout" {
		t.Fatalf("slow loader: %+v", p)
	}
}

func captureProbeLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	old := g.Log().GetWriter()
	g.Log().SetWriter(&logs)
	t.Cleanup(func() { g.Log().SetWriter(old) })
	return &logs
}

func TestProbeAndCandidateLogRedactedKMSError(t *testing.T) {
	logs := captureProbeLog(t)
	master := MasterKeyConfig{Mode: ModeKMS, Provider: "aws", Region: "us-east-1", KeyID: "test"}
	useSettings(t, Settings{Current: &master})
	orig := kmsEncrypt
	t.Cleanup(func() { kmsEncrypt = orig })
	kmsEncrypt = func(context.Context, kms.Config, []byte) ([]byte, error) {
		return nil, errors.New("AccessDeniedException in us-east-1 secretAccessKey=never-show-me")
	}
	ctx := t.Context()
	for _, candidate := range []bool{false, true} {
		logs.Reset()
		var reason string
		if candidate {
			reason = CheckCandidate(ctx, master)
		} else {
			reason = Probe(ctx).Reason
		}
		text := logs.String()
		if reason != "kms_denied" || !strings.Contains(text, "check=wrap") || !strings.Contains(text, "reason=kms_denied") ||
			!strings.Contains(text, "AccessDeniedException in us-east-1") || strings.Contains(text, "never-show-me") || !strings.Contains(text, "[REDACTED]") {
			t.Fatalf("candidate=%t: missing or unsafe KMS diagnostic", candidate)
		}
	}
}

func TestProbePanicLogsOnlyStep(t *testing.T) {
	logs := captureProbeLog(t)
	p, _ := ProbeWithLoader(t.Context(), func(context.Context) (Settings, error) { panic("secret-panic-value") })
	text := logs.String()
	if p.Status != ProbeFail || p.Check != "config" || !strings.Contains(text, "check=config") || !strings.Contains(text, "ERRO") || strings.Contains(text, "secret-panic-value") {
		t.Fatal("missing recovery event or exposed panic payload")
	}
}

func TestProbeDenialClassification(t *testing.T) {
	master := MasterKeyConfig{Mode: ModeKMS, Provider: "aws", Region: "us-east-1", KeyID: "test"}
	useSettings(t, Settings{Current: &master})
	orig := kmsEncrypt
	t.Cleanup(func() { kmsEncrypt = orig })
	for _, tc := range []struct{ msg, want string }{
		{"bad region requestId=ac403bc", "kms_error"},
		{"bad region requestId=140109", "kms_error"},
		{"AccessDeniedException", "kms_denied"},
		{"permission_denied", "kms_denied"},
	} {
		kmsEncrypt = func(context.Context, kms.Config, []byte) ([]byte, error) {
			return nil, fmt.Errorf("wrapped: %w", errors.New(tc.msg))
		}
		if got := Probe(t.Context()).Reason; got != tc.want {
			t.Errorf("%q: got %s, want %s", tc.msg, got, tc.want)
		}
	}
}

type probeResponseError int

func (e probeResponseError) Error() string       { return "request failed" }
func (e probeResponseError) HTTPStatusCode() int { return int(e) }

func TestProbeDenialUsesWrappedHTTPStatus(t *testing.T) {
	for _, code := range []int{401, 403, 429, 500} {
		err := fmt.Errorf("cloud service: %w", probeResponseError(code))
		if kmsAccessDenied(err) != (code == 401 || code == 403) {
			t.Errorf("incorrect denial classification for HTTP status %d", code)
		}
	}
}

func TestProbeStateTimeBounds(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		offset time.Duration
		want   string
	}{
		{-130 * time.Second, ProbeOK},
		{-130*time.Second - time.Millisecond, "expired"},
		{10 * time.Second, ProbeOK},
		{10*time.Second + time.Millisecond, "expired"},
	} {
		p := ProbeResult{Status: ProbeOK, Ref: "current", At: now.Add(tc.offset)}
		if got := p.State("current", now); got != tc.want {
			t.Errorf("offset %s: got %s, want %s", tc.offset, got, tc.want)
		}
	}
}
