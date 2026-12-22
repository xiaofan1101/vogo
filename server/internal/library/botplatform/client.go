package botplatform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gorilla/websocket"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/outboundhttp"
)

const (
	// requestTimeout 是一次平台请求的上限，与告警 Webhook 一致。
	requestTimeout = 10 * time.Second
	// maxResponseBytes 是平台响应的读取上限；群列表一页最多 100 个群，远小于它。
	maxResponseBytes = 1 << 20
	// tokenEarlyRenewal 是令牌到期前提前换新的时间。
	tokenEarlyRenewal = 5 * time.Minute
	// groupPageSize、maxGroupPages 限定列群的请求数：最多 2000 个群。
	groupPageSize = 100
	maxGroupPages = 20
)

// ErrUserNotFound 表示平台明确说查不到这个人；平台暂时不可用时返回别的错误。
var ErrUserNotFound = inputerror.Internal("bot.reason_user_not_found")

// Client 调用各平台接口，并在进程内缓存应用令牌。
type Client struct {
	http   *http.Client
	now    func() time.Time
	mu     sync.Mutex
	tokens map[[sha256.Size]byte]cachedToken
	// dialStream 建立钉钉 Stream 连接；测试换成连本机的模拟服务。
	dialStream func(ctx context.Context, address string) (*websocket.Conn, error)
}

type cachedToken struct {
	value     string
	expiresAt time.Time
}

// New 创建使用统一出站检查的客户端。平台地址都是固定的官方域名，不允许内网地址。
func New() (*Client, error) {
	policy, err := outboundhttp.NewPolicy(nil, nil)
	if err != nil {
		return nil, gerror.Wrap(err, "机器人出站策略无效")
	}
	return newClient(outboundhttp.NewClient(policy, requestTimeout), time.Now), nil
}

func newClient(client *http.Client, now func() time.Time) *Client {
	return &Client{http: client, now: now, tokens: map[[sha256.Size]byte]cachedToken{}, dialStream: dialDingTalkStream}
}

// response 是一次平台请求的返回。lost 表示没有收到完整响应，请求可能已经被处理；同时 notSent 为真时请求确定没有发出。
type response struct {
	status  int
	body    []byte
	lost    bool
	notSent bool
}

// call 发送一次请求。请求地址里有令牌或密钥，网络错误的原文不能外传，只标记 lost 和 notSent。
func (c *Client) call(ctx context.Context, method, target string, header map[string]string, payload any) response {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return response{lost: true}
		}
		body = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return response{lost: true}
	}
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	request.Header.Set("User-Agent", "Vogo-Bot/1.0")
	for name, value := range header {
		request.Header.Set(name, value)
	}
	reply, err := outboundhttp.Do(c.http, request)
	if err != nil {
		return response{lost: true, notSent: outboundhttp.IsNotSent(err)}
	}
	defer reply.Body.Close()
	data, err := io.ReadAll(io.LimitReader(reply.Body, maxResponseBytes+1))
	if err != nil || len(data) > maxResponseBytes {
		return response{lost: true}
	}
	return response{status: reply.StatusCode, body: data}
}

// code 取出平台错误码：企业微信、钉钉旧接口用 errcode，飞书、钉钉新接口用 code。没有时返回空串。
func (r response) code() string {
	var data struct {
		ErrCode json.RawMessage `json:"errcode"`
		Code    json.RawMessage `json:"code"`
	}
	if json.Unmarshal(r.body, &data) != nil {
		return ""
	}
	raw := data.ErrCode
	if len(raw) == 0 {
		raw = data.Code
	}
	return strings.Trim(string(raw), `"`)
}

func (r response) decode(target any) bool { return json.Unmarshal(r.body, target) == nil }

// outcome 按状态码和错误码判断结果。succeeded 说明响应里有平台的成功标志。
func (r response) outcome(platform string, succeeded bool) Result {
	if r.notSent {
		return platformBusy()
	}
	if outboundhttp.IsRedirect(r.status) {
		return redirected(r.status)
	}
	if r.lost || r.status >= http.StatusInternalServerError {
		return unconfirmed()
	}
	code := r.code()
	if code != "" && code != "0" {
		if build, ok := resultCodes[platform][code]; ok {
			return build()
		}
		if r.status == http.StatusTooManyRequests {
			return rateLimited(0)
		}
		return rejected(code)
	}
	switch {
	case r.status == http.StatusTooManyRequests:
		return rateLimited(0)
	case r.status == http.StatusUnauthorized:
		return tokenRejectedOnce()
	case r.status >= http.StatusBadRequest:
		return rejected(strconv.Itoa(r.status))
	case r.status >= http.StatusOK && r.status < http.StatusMultipleChoices && succeeded:
		return sent()
	default:
		return unconfirmed()
	}
}

// Send 把一条消息发到一处。sendKey 是这次投递的标识，同一条投递重试时不变，支持去重的平台用它避免重复。
func (c *Client) Send(ctx context.Context, config Config, target Target, message Message, sendKey string) Result {
	if target.Kind == TargetWebhook {
		return c.sendWebhook(ctx, config, message)
	}
	if config.Platform == Telegram {
		return c.sendTelegram(ctx, config, target, message)
	}
	return c.withToken(ctx, config, func(token string) Result {
		switch config.Platform {
		case Feishu, Lark:
			return c.sendFeishu(ctx, config, token, target, message, sendKey)
		case WeCom:
			return c.sendWeCom(ctx, config, token, target, message)
		case DingTalk:
			return c.sendDingTalk(ctx, config, token, target, message)
		}
		return failed(i18n.M("bot.platform_unsupported"))
	})
}

// withToken 取令牌后执行 send；平台说令牌失效时重取一次再执行，仍然失效就按凭据无效返回，不循环。
func (c *Client) withToken(ctx context.Context, config Config, send func(token string) Result) Result {
	for attempt := 0; ; attempt++ {
		token, failure := c.token(ctx, config)
		if failure != nil {
			return *failure
		}
		result := send(token)
		if !result.tokenRejected {
			return result
		}
		c.forgetToken(config)
		if attempt > 0 {
			return credentialsRejected()
		}
	}
}

func tokenKey(config Config) [sha256.Size]byte {
	return sha256.Sum256([]byte(appIdentity(config) + "\x00" + config.App.Secret))
}

func (c *Client) token(ctx context.Context, config Config) (string, *Result) {
	key := tokenKey(config)
	c.mu.Lock()
	cached, ok := c.tokens[key]
	c.mu.Unlock()
	if ok && c.now().Before(cached.expiresAt) {
		return cached.value, nil
	}
	value, lifetime, failure := c.requestToken(ctx, config)
	if failure != nil {
		return "", failure
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for other, item := range c.tokens {
		if !c.now().Before(item.expiresAt) {
			delete(c.tokens, other)
		}
	}
	c.tokens[key] = cachedToken{value: value, expiresAt: c.now().Add(lifetime - tokenEarlyRenewal)}
	return value, nil
}

func (c *Client) forgetToken(config Config) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.tokens, tokenKey(config))
}

// requestToken 取应用令牌。这一步失败时消息确定没有发出，所以都是「失败」，没有「结果待确认」。
func (c *Client) requestToken(ctx context.Context, config Config) (string, time.Duration, *Result) {
	var reply response
	switch config.Platform {
	case Feishu, Lark:
		reply = c.requestFeishuToken(ctx, config)
	case WeCom:
		reply = c.requestWeComToken(ctx, config)
	case DingTalk:
		reply = c.requestDingTalkToken(ctx, config)
	default:
		failure := failed(i18n.M("bot.platform_unsupported"))
		return "", 0, &failure
	}
	var data struct {
		TenantToken string `json:"tenant_access_token"`
		WeComToken  string `json:"access_token"`
		DingToken   string `json:"accessToken"`
		Expire      int64  `json:"expire"`
		ExpiresIn   int64  `json:"expires_in"`
		ExpireIn    int64  `json:"expireIn"`
	}
	if reply.lost || reply.status >= http.StatusInternalServerError {
		failure := platformBusy()
		return "", 0, &failure
	}
	_ = reply.decode(&data)
	value := data.TenantToken + data.WeComToken + data.DingToken
	if result := reply.outcome(config.Platform, value != ""); result.Status != StatusSent {
		// 取令牌被拒绝时，没有专门对应的错误码都是应用标识或密钥不对。
		if result.Status == StatusUnknown || result.tokenRejected || result.Reason.Key == "bot.reason_rejected" {
			result = credentialsRejected()
		}
		return "", 0, &result
	}
	return value, time.Duration(data.Expire+data.ExpiresIn+data.ExpireIn) * time.Second, nil
}

// asError 把结果转成给页面看的报错。
func (r Result) asError() error {
	if r.Status == StatusSent {
		return nil
	}
	return inputerror.Invalid(r.Reason.Key, r.Reason.Params)
}

// Check 用当前凭据重新取一次令牌，确认应用标识和密钥有效。
func (c *Client) Check(ctx context.Context, config Config) error {
	if config.Platform == Telegram {
		return c.checkTelegram(ctx, config).asError()
	}
	c.forgetToken(config)
	if _, failure := c.token(ctx, config); failure != nil {
		return failure.asError()
	}
	return nil
}

// ListGroups 列出机器人所在的群。只有飞书和 Lark 提供这个接口。
func (c *Client) ListGroups(ctx context.Context, config Config) ([]Group, error) {
	if config.Platform != Feishu && config.Platform != Lark {
		return nil, inputerror.Invalid("bot.group_list_unsupported")
	}
	var groups []Group
	result := c.withToken(ctx, config, func(token string) Result {
		var outcome Result
		groups, outcome = c.listFeishuGroups(ctx, config, token)
		return outcome
	})
	return groups, result.asError()
}

// CreateGroup 用企业微信应用建一个群。企业微信的应用只能往自己建的群里发。
func (c *Client) CreateGroup(ctx context.Context, config Config, name string, userIDs []string) (Group, error) {
	if config.Platform != WeCom {
		return Group{}, inputerror.Invalid("bot.group_create_unsupported")
	}
	var group Group
	result := c.withToken(ctx, config, func(token string) Result {
		var outcome Result
		group, outcome = c.createWeComGroup(ctx, token, name, userIDs)
		return outcome
	})
	return group, result.asError()
}

// FindUser 按手机号、邮箱查平台用户编号。misses 是平台回答「查无此人」的次数，企业微信对这个次数有限制，调用方要计数。
func (c *Client) FindUser(ctx context.Context, config Config, phone, email string) (id string, misses int, err error) {
	phone, email = platformPhone(phone), strings.TrimSpace(email)
	if config.Platform == DingTalk {
		email = ""
	}
	if !SupportsPrivate(config.Platform) || (phone == "" && email == "") {
		return "", 0, ErrUserNotFound
	}
	result := c.withToken(ctx, config, func(token string) Result {
		var outcome Result
		var missed int
		switch config.Platform {
		case Feishu, Lark:
			id, missed, outcome = c.findFeishuUser(ctx, config, token, phone, email)
		case WeCom:
			id, missed, outcome = c.findWeComUser(ctx, token, phone, email)
		default:
			id, missed, outcome = c.findDingTalkUser(ctx, token, phone)
		}
		misses += missed
		return outcome
	})
	if result.Status == StatusSent {
		if id == "" {
			return "", misses, ErrUserNotFound
		}
		return id, misses, nil
	}
	if result.Status == StatusUnknown {
		// 查人没有等到响应时，消息还没有开始发。
		result = platformBusy()
	}
	err = inputerror.Internal(result.Reason.Key, result.Reason.Params)
	if result.Temporary || result.Status == StatusRetry {
		err = &temporaryError{err}
	}
	return "", misses, err
}

// temporaryError 标记过一会儿再查可能成功的查人失败。
type temporaryError struct{ error }

func (e *temporaryError) Unwrap() error { return e.error }

// IsTemporary 判断查人失败是不是暂时的：平台没有响应，或请求太频繁。
func IsTemporary(err error) bool {
	var target *temporaryError
	return errors.As(err, &target)
}

// IsUserNotFound 判断是不是平台明确回答查无此人。
func IsUserNotFound(err error) bool { return errors.Is(err, ErrUserNotFound) }

// platformPhone 去掉号码里的空格、横线和括号；中国大陆号码去掉 +86，其他地区保留 + 和国家码。
func platformPhone(phone string) string {
	phone = strings.Map(func(char rune) rune {
		if (char >= '0' && char <= '9') || char == '+' {
			return char
		}
		return -1
	}, phone)
	if rest, ok := strings.CutPrefix(phone, "00"); ok {
		phone = "+" + rest
	}
	return strings.TrimPrefix(phone, "+86")
}
