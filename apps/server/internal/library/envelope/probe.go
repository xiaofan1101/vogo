package envelope

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/kms"
	"vogo/internal/library/safelog"
)

const (
	ProbeOK           = "ok"
	ProbeFail         = "fail"
	ProbeUnconfigured = "unconfigured"
	ProbeTimeout      = 10 * time.Second
	ProbeInterval     = time.Minute
	// 允许漏报一轮，再给下一次探测留足超时时间。2 × 60 秒 + 10 秒 = 130 秒。
	ProbeMaxAge = 2*ProbeInterval + ProbeTimeout
)

// ProbeResult 不含原始错误和临时密钥。时间单独存入节点时间列。
type ProbeResult struct {
	Status string    `json:"status"`
	Check  string    `json:"check"`
	Reason string    `json:"reason"`
	Ref    string    `json:"ref"`
	At     time.Time `json:"-"`
}

// Probe 每次都调用注册的加载器。探测不刷新业务配置、文件表、数据密钥和签名根缓存。
func Probe(ctx context.Context) ProbeResult {
	result, err := ProbeWithCause(ctx)
	if result.Status == ProbeFail {
		result.WarnFailure(ctx, err)
	}
	return result
}

// ProbeWithCause 单独返回故障原因，由定时任务决定是否记录，禁止把错误存入结果或节点表。
func ProbeWithCause(ctx context.Context) (ProbeResult, error) {
	return ProbeWithLoader(ctx, func(ctx context.Context) (Settings, error) {
		settingsMu.Lock()
		load := settingsLoader
		settingsMu.Unlock()
		if load == nil {
			return DefaultSettings(), nil
		}
		if err := ctx.Err(); err != nil {
			return Settings{}, err
		}
		return load(ctx)
	})
}

// WarnFailure 只供服务端诊断。原始错误必须经过脱敏，监控事件和对外结果只保留固定编码。
func (p ProbeResult) WarnFailure(ctx context.Context, err error) {
	if err == nil {
		g.Log().Warningf(ctx, "主密钥探测失败 node=local check=%s reason=%s", p.Check, p.Reason)
		return
	}
	g.Log().Warningf(ctx, "主密钥探测失败 node=local check=%s reason=%s error=%s", p.Check, p.Reason, safelog.DiagnosticError(err))
}

// ProbeWithLoader 供只读诊断和服务共用。错误与可公开的状态分开传递。
func ProbeWithLoader(ctx context.Context, load func(context.Context) (Settings, error)) (ProbeResult, error) {
	ctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	// 文件系统和 SDK 的凭据发现可能不响应 context。超时后停止等待，不发布迟到的结果。
	var current atomic.Pointer[ProbeResult]
	step := func(check, ref string) { current.Store(&ProbeResult{Check: check, Ref: ref}) }
	step("config", "")
	type outcome struct {
		result ProbeResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		var out outcome
		defer func() {
			if recover() != nil {
				last := current.Load()
				// panic 值可能包含原始请求或凭据，只报告出错的步骤。
				g.Log().Errorf(ctx, "主密钥探测发生 panic check=%s", last.Check)
				reason := "kms_error"
				if last.Check == "config" {
					reason = "config_unreadable"
				}
				out.result = last.failed(ctx, last.Check, reason, nil)
				if last.Check == "config" {
					out.err = errors.New("encryption settings unavailable")
				}
			}
			done <- out
		}()
		out.result, out.err = runProbe(ctx, load, step)
	}()
	select {
	case <-ctx.Done():
		last := current.Load()
		return ProbeResult{Status: ProbeFail, Check: last.Check, Reason: "kms_timeout", Ref: last.Ref, At: time.Now()}, nil
	case out := <-done:
		out.result.At = time.Now()
		return out.result, out.err
	}
}

func runProbe(ctx context.Context, load func(context.Context) (Settings, error), step func(string, string)) (ProbeResult, error) {
	var p ProbeResult
	settings, err := load(ctx)
	if err != nil {
		return p.failed(ctx, "config", "config_unreadable", err), err
	}
	if ctx.Err() != nil {
		return p.failed(ctx, "config", "kms_timeout", ctx.Err()), nil
	}
	if settings.Current == nil {
		return ProbeResult{Status: ProbeUnconfigured}, nil
	}
	m := *settings.Current
	if !validMaster(m) {
		return p.failed(ctx, "config", "config_unreadable", nil), nil
	}
	p.Ref = m.Ref().String()
	step("wrap", p.Ref)
	local, check, reason, err := testMaster(ctx, m, func() { step("unwrap", p.Ref) })
	if err != nil {
		return p.failed(ctx, check, reason, err), err
	}
	defer clear(local)
	step("signing", p.Ref)
	root, err := probeSigningKey(ctx, settings, local)
	if err != nil {
		return p.failed(ctx, "signing", "signing_unreadable", err), err
	}
	defer clear(root)
	signingMu.Lock()
	mismatch := signingRoot != nil && subtle.ConstantTimeCompare(root, signingRoot) != 1
	signingMu.Unlock()
	if mismatch {
		return p.failed(ctx, "signing", "signing_mismatch", nil), nil
	}
	if ctx.Err() != nil {
		return p.failed(ctx, "signing", "kms_timeout", ctx.Err()), nil
	}
	p.Status = ProbeOK
	return p, nil
}

func validMaster(m MasterKeyConfig) bool {
	switch m.Mode {
	case ModeLocal:
		fp, err := hex.DecodeString(m.Fingerprint)
		return err == nil && len(fp) == fingerprintSize
	case ModeKMS:
		return kms.ValidatePlatformConfig(m.kmsConfig()) == nil
	}
	return false
}

func (p ProbeResult) failed(ctx context.Context, check, reason string, err error) ProbeResult {
	var netErr net.Error
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
		reason = "kms_timeout"
	} else if err != nil && (reason == "kms_error" || check == "signing") && kmsAccessDenied(err) {
		reason = "kms_denied"
	}
	p.Status, p.Check, p.Reason = ProbeFail, check, reason
	return p
}

// 优先读取 SDK 的 HTTP 状态。文本中只匹配明确的拒绝标记，避免把请求编号当成状态码。
func kmsAccessDenied(err error) bool {
	var response interface{ HTTPStatusCode() int }
	if errors.As(err, &response) {
		switch response.HTTPStatusCode() {
		case http.StatusUnauthorized, http.StatusForbidden:
			return true
		}
	}
	detail := strings.ToLower(err.Error())
	for _, code := range []string{"accessdenied", "access denied", "permissiondenied", "permission denied", "permission_denied", "forbidden", "unauthorized", "not authorized"} {
		if strings.Contains(detail, code) {
			return true
		}
	}
	return false
}

// CheckCandidate 用于保存候选配置前的自检。此时签名信封尚未创建或换钥。
func CheckCandidate(ctx context.Context, m MasterKeyConfig) string {
	ctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	local, check, reason, err := testMaster(ctx, m, nil)
	clear(local)
	if err != nil {
		failure := (ProbeResult{}).failed(ctx, check, reason, err)
		failure.WarnFailure(ctx, err)
		return failure.Reason
	}
	return ""
}

// testMaster 成功时将这次从文件读取的密钥交给调用方继续验证签名，调用方负责清零。
func testMaster(ctx context.Context, m MasterKeyConfig, beforeUnwrap func()) ([]byte, string, string, error) {
	id := make([]byte, dataKeyIDSize)
	plain := make([]byte, dataKeySize)
	defer clear(plain)
	rand.Read(id)
	rand.Read(plain)
	var local, wrapped []byte
	var err error
	if m.Mode == ModeLocal {
		var mismatch bool
		local, _, mismatch, err = inspectLocalKeys(ctx, m.Fingerprint)
		if len(local) == 0 {
			if mismatch {
				return nil, "wrap", "fingerprint_mismatch", errMalformed
			}
			if err == nil {
				err = ErrLocalKeyNotFound
			}
			return nil, "wrap", "key_file_missing", err
		}
		wrapped, err = localWrap(local, plain, id)
	} else {
		text := base64.StdEncoding.AppendEncode(nil, plain)
		defer clear(text)
		wrapped, err = kmsEncrypt(ctx, m.kmsConfig(), text)
	}
	if err != nil {
		clear(local)
		return nil, "wrap", "kms_error", err
	}
	defer clear(wrapped)
	if err = ctx.Err(); err != nil {
		clear(local)
		return nil, "wrap", "kms_timeout", err
	}
	if beforeUnwrap != nil {
		beforeUnwrap()
	}
	got, err := probeUnwrap(ctx, m, local, wrapped, id)
	defer clear(got)
	if err != nil || subtle.ConstantTimeCompare(got, plain) != 1 {
		clear(local)
		if err == nil {
			err = errMalformed
		}
		return nil, "unwrap", "kms_error", err
	}
	return local, "", "", nil
}

func probeUnwrap(ctx context.Context, m MasterKeyConfig, local, wrapped, id []byte) ([]byte, error) {
	if m.Mode == ModeLocal {
		return localUnwrap(local, wrapped, id)
	}
	text, err := kmsDecrypt(ctx, m.kmsConfig(), wrapped)
	if err != nil {
		return nil, err
	}
	defer clear(text)
	key := make([]byte, base64.StdEncoding.DecodedLen(len(text)))
	n, err := base64.StdEncoding.Decode(key, text)
	if err != nil || n != dataKeySize {
		clear(key)
		return nil, errMalformed
	}
	return key[:n], nil
}

func probeSigningKey(ctx context.Context, s Settings, local []byte) ([]byte, error) {
	v, err := parse(s.SigningKey)
	if err != nil || v.Algorithm != AlgorithmAES256GCM {
		return nil, errMalformed
	}
	// 只允许当前主密钥作答，历史密钥即使可用也不能掩盖故障。
	for _, entry := range v.Keys {
		if !sameKey(entry, s.Current.envelopeKey()) || entry.WrapAlgorithm != WrapDefault {
			continue
		}
		key, err := probeUnwrap(ctx, *s.Current, local, entry.Wrapped, v.DataKeyID)
		if err != nil {
			return nil, err
		}
		defer clear(key)
		aead, err := newGCM(key)
		if err != nil {
			return nil, err
		}
		root, err := aead.Open(nil, v.Nonce, v.Ciphertext, signingBinding().aad(v.Algorithm, v.DataKeyID))
		if err != nil || len(root) != dataKeySize {
			clear(root)
			return nil, errMalformed
		}
		return root, nil
	}
	return nil, ErrDataKeyUnavailable
}

// LocalKeyFingerprints 只读磁盘，不触发开发模式的自动生成或更新内存中的文件表。
func LocalKeyFingerprints(ctx context.Context) ([]string, error) {
	_, fps, _, err := inspectLocalKeys(ctx, "")
	return fps, err
}

// 文件名可以由运维指定，因此仍按文件内容确定指纹。标准文件名另能识别同名文件被替换。
func inspectLocalKeys(ctx context.Context, want string) (key []byte, fps []string, mismatch bool, err error) {
	dir := LocalKeyDir()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, false, nil
	}
	if err != nil {
		return nil, nil, false, err
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return nil, nil, false, ctx.Err()
		}
		path := filepath.Join(dir, entry.Name())
		info, e := os.Stat(path)
		if e != nil {
			if err == nil {
				err = e
			}
			continue
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			continue
		}
		raw, e := os.ReadFile(path)
		if e != nil {
			if err == nil {
				err = e
			}
			continue
		}
		decoded, e := base64.StdEncoding.AppendDecode(nil, bytes.TrimSpace(raw))
		clear(raw)
		if e == nil && len(decoded) == dataKeySize {
			fp := Fingerprint(decoded)
			if fp == want {
				return decoded, nil, false, nil
			}
			if want == "" {
				fps = append(fps, fp)
			}
		}
		clear(decoded)
		if match := localKeyFileNamePattern.FindStringSubmatch(entry.Name()); match != nil && match[1] == want {
			mismatch = true
		}
	}
	return nil, fps, mismatch, err
}

// State 区分从未上报和报告失效。调用方只对在线节点使用。
func (p ProbeResult) State(ref string, now time.Time) string {
	if p.At.IsZero() {
		return "pending"
	}
	if p.Ref != ref || now.Sub(p.At) > ProbeMaxAge || p.At.After(now.Add(ProbeTimeout)) {
		return "expired"
	}
	switch p.Status {
	case ProbeOK:
		if ref != "" && p.Check == "" && p.Reason == "" {
			return ProbeOK
		}
	case ProbeFail:
		// 不把节点表中未知编码透传给页面。
		checks, reasons := ProbeChecks(), ProbeReasons()
		if slices.Contains(checks[:], p.Check) && slices.Contains(reasons[:], p.Reason) {
			return ProbeFail
		}
	case ProbeUnconfigured:
		if ref == "" && p.Check == "" && p.Reason == "" {
			return ProbeUnconfigured
		}
	}
	return "expired"
}

// ProbeChecks 按依赖顺序列出检查项，失败后未运行的步骤不能显示成成功。
func ProbeChecks() [4]string { return [...]string{"config", "wrap", "unwrap", "signing"} }

// ProbeReasons 只允许这些固定原因出现在节点诊断和前端接口里。
func ProbeReasons() [8]string {
	return [...]string{"config_unreadable", "key_file_missing", "fingerprint_mismatch", "kms_denied", "kms_timeout", "kms_error", "signing_unreadable", "signing_mismatch"}
}

func (p ProbeResult) CheckStatus(check string) string {
	if p.Status == ProbeUnconfigured {
		return "skipped"
	}
	for _, step := range ProbeChecks() {
		if p.Check == step {
			if step == check {
				return ProbeFail
			}
			return "skipped"
		}
		if step == check {
			return ProbeOK
		}
	}
	return "skipped"
}
