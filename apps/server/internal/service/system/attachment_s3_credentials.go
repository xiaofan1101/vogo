package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/security/safelog"
)

// S3 / MinIO 存储没有填写 AK/SK 时，凭据依次取自环境变量、容器凭据端点（ECS/EKS）和 EC2 实例元数据（IMDSv2）。
// 后两者给的是有过期时间的临时凭据。每次签名、上传、删除都实时获取，一次请求会多出最多 3 次元数据请求；
// AWS 对 IMDS 按实例限速并要求缓存凭据，被限速后全站附件都不可用。这里按存储配置缓存临时凭据，到期前提前刷新，
// 并发请求合并为一次获取，刷新失败时继续使用尚未过期的旧凭据。凭据内容不写日志。
const (
	s3IMDSEndpoint                = "http://169.254.169.254"
	s3ContainerCredentialEndpoint = "http://169.254.170.2"
	// s3IMDSTokenTTLSeconds：IMDSv2 会话令牌的有效期（秒），取 AWS 允许的最大值 6 小时；令牌只在一次获取过程中使用。
	s3IMDSTokenTTLSeconds = "21600"
	// s3CredentialRequestTimeout：凭据端点单步请求的超时。端点在本机链路上，正常在毫秒级响应。
	s3CredentialRequestTimeout = 2 * time.Second
	// s3MetadataResponseMaxBytes：IMDS 会话令牌和角色名响应的读取上限，两者都只有几十字节。
	s3MetadataResponseMaxBytes = 2048
	// s3CredentialResponseMaxBytes：临时凭据 JSON 的读取上限，AccessKey、SecretKey 和会话令牌合计约 2 KiB。
	s3CredentialResponseMaxBytes = 4096
	// s3RoleCredentialRefreshBefore：临时凭据到期前提前刷新的时间。AWS 在旧凭据到期前至少 5 分钟提供新凭据，
	// 提前 5 分钟刷新能拿到新凭据，刚签出的链接和进行中的上传也不会用到即将过期的凭据。
	s3RoleCredentialRefreshBefore = 5 * time.Minute
	// s3RoleCredentialDefaultTTL：凭据端点没有返回过期时间时的缓存时长，扣除提前量后每 10 分钟重新获取一次。
	s3RoleCredentialDefaultTTL = 15 * time.Minute
	// s3RoleCredentialRetryInterval：刷新没拿到新凭据（获取失败，或拿到的仍临近过期）而旧凭据还没过期时，
	// 这段时间内继续用旧凭据、不再请求，避免凭据端点限速时每个请求都去重试而加剧限速。
	s3RoleCredentialRetryInterval = 30 * time.Second
)

type awsCredentialResponse struct {
	AccessKeyID     string `json:"AccessKeyId"`
	SecretAccessKey string `json:"SecretAccessKey"`
	Token           string `json:"Token"`
	Expiration      string `json:"Expiration"`
}

// s3RoleCredentials 是进程内的云上角色凭据缓存。
var s3RoleCredentials = newS3RoleCredentialCache(fetchS3RoleCredentials, time.Now)

// resolveS3CredentialsFallback 返回存储配置 storageID 使用的凭据：配置了 AK/SK 时直接使用，否则依次使用环境变量和云上角色。
func resolveS3CredentialsFallback(ctx context.Context, storageID int64, creds s3Credentials) (s3Credentials, error) {
	if creds.AccessKey != "" && creds.SecretKey != "" {
		return creds, nil
	}
	if creds = s3CredentialsFromEnv(); creds.AccessKey != "" && creds.SecretKey != "" {
		return creds, nil
	}
	if creds, err := s3RoleCredentials.get(ctx, storageID); err == nil {
		return creds, nil
	}
	return s3Credentials{}, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "S3 凭证不存在，请配置 AK/SK 或使用云上 Role")
}

func s3CredentialsFromEnv() s3Credentials {
	return s3Credentials{
		AccessKey:    strings.TrimSpace(os.Getenv("AWS_ACCESS_KEY_ID")),
		SecretKey:    strings.TrimSpace(os.Getenv("AWS_SECRET_ACCESS_KEY")),
		SessionToken: strings.TrimSpace(os.Getenv("AWS_SESSION_TOKEN")),
	}
}

type s3RoleCredentialCache struct {
	fetch   func(context.Context) (s3Credentials, time.Time, error)
	now     func() time.Time
	mu      sync.Mutex
	entries map[int64]*s3RoleCredentialEntry
}

type s3RoleCredentialEntry struct {
	creds     s3Credentials
	expiresAt time.Time
	// nextAttempt 之前不再刷新，继续使用未过期的旧凭据。
	nextAttempt time.Time
	inflight    *s3RoleCredentialCall
}

// s3RoleCredentialCall 是一次进行中的获取；同时到达且没有可用旧凭据的请求等待并共用它的结果，不各自去取。
type s3RoleCredentialCall struct {
	done  chan struct{}
	creds s3Credentials
	err   error
}

func newS3RoleCredentialCache(fetch func(context.Context) (s3Credentials, time.Time, error), now func() time.Time) *s3RoleCredentialCache {
	return &s3RoleCredentialCache{fetch: fetch, now: now, entries: make(map[int64]*s3RoleCredentialEntry)}
}

// usable 判断不发起获取、直接使用缓存凭据是否可行：凭据未过期，且未到刷新时间、刚刷新失败或正在由其他请求刷新。
func (e *s3RoleCredentialEntry) usable(now time.Time) bool {
	if !now.Before(e.expiresAt) {
		return false
	}
	return now.Before(e.expiresAt.Add(-s3RoleCredentialRefreshBefore)) || now.Before(e.nextAttempt) || e.inflight != nil
}

// get 返回存储配置 storageID 使用的云上角色凭据。缓存按存储配置区分，一个存储配置的凭据不会交给另一个；
// 尚未保存的配置（ID 不大于 0，例如保存前的连通性测试）不使用缓存。
func (c *s3RoleCredentialCache) get(ctx context.Context, storageID int64) (s3Credentials, error) {
	if storageID <= 0 {
		creds, _, err := c.fetch(ctx)
		return creds, err
	}
	c.mu.Lock()
	entry := c.entries[storageID]
	if entry == nil {
		entry = &s3RoleCredentialEntry{}
		c.entries[storageID] = entry
	}
	if entry.usable(c.now()) {
		creds := entry.creds
		c.mu.Unlock()
		return creds, nil
	}
	call := entry.inflight
	leader := call == nil
	if leader {
		call = &s3RoleCredentialCall{done: make(chan struct{})}
		entry.inflight = call
	}
	c.mu.Unlock()
	if leader {
		c.refresh(ctx, entry, call)
	}
	select {
	case <-call.done:
		return call.creds, call.err
	case <-ctx.Done():
		return s3Credentials{}, ctx.Err()
	}
}

// refresh 获取新凭据并写入缓存。获取结果由所有等待的请求共用，不随发起请求的取消而中断，每一步请求有各自的超时。
func (c *s3RoleCredentialCache) refresh(ctx context.Context, entry *s3RoleCredentialEntry, call *s3RoleCredentialCall) {
	creds, expiresAt, err := c.fetch(context.WithoutCancel(ctx))
	if err != nil {
		g.Log().Warningf(ctx, "S3 云上角色凭据获取失败 error=%s", safelog.DiagnosticError(err))
	}

	c.mu.Lock()
	defer func() {
		entry.inflight = nil
		c.mu.Unlock()
		close(call.done)
	}()
	now := c.now()
	if err == nil {
		if expiresAt.IsZero() {
			expiresAt = now.Add(s3RoleCredentialDefaultTTL)
		}
		entry.creds, entry.expiresAt = creds, expiresAt
	}
	if !now.Before(entry.expiresAt.Add(-s3RoleCredentialRefreshBefore)) {
		entry.nextAttempt = now.Add(s3RoleCredentialRetryInterval)
	}
	if now.Before(entry.expiresAt) {
		call.creds = entry.creds
		return
	}
	if err == nil {
		err = gerror.New("云上角色返回的 S3 临时凭证已过期")
	}
	call.err = err
}

// fetchS3RoleCredentials 设置了容器凭据端点时先取容器凭据，失败或未设置时取 EC2 实例元数据。
func fetchS3RoleCredentials(ctx context.Context) (s3Credentials, time.Time, error) {
	var containerErr error
	if uri := s3ContainerCredentialURI(); uri != "" {
		creds, expiresAt, err := fetchS3CredentialJSON(ctx, uri, map[string]string{
			"Authorization": strings.TrimSpace(os.Getenv("AWS_CONTAINER_AUTHORIZATION_TOKEN")),
		})
		if err == nil {
			return creds, expiresAt, nil
		}
		containerErr = fmt.Errorf("容器凭据端点: %w", err)
	}
	creds, expiresAt, err := s3CredentialsFromIMDS(ctx, s3IMDSEndpoint)
	if err != nil {
		return s3Credentials{}, time.Time{}, errors.Join(containerErr, fmt.Errorf("实例元数据: %w", err))
	}
	return creds, expiresAt, nil
}

func s3ContainerCredentialURI() string {
	if uri := strings.TrimSpace(os.Getenv("AWS_CONTAINER_CREDENTIALS_FULL_URI")); uri != "" {
		return uri
	}
	if relative := strings.TrimSpace(os.Getenv("AWS_CONTAINER_CREDENTIALS_RELATIVE_URI")); relative != "" {
		return s3ContainerCredentialEndpoint + relative
	}
	return ""
}

// s3CredentialsFromIMDS 按 IMDSv2 流程取凭据：先换会话令牌，再取实例角色名，最后取该角色的临时凭据。
func s3CredentialsFromIMDS(ctx context.Context, endpoint string) (s3Credentials, time.Time, error) {
	requestCtx, cancel := context.WithTimeout(ctx, s3CredentialRequestTimeout)
	defer cancel()
	token, err := readS3MetadataText(requestCtx, http.MethodPut, endpoint+"/latest/api/token", map[string]string{
		"X-aws-ec2-metadata-token-ttl-seconds": s3IMDSTokenTTLSeconds,
	})
	if err != nil {
		return s3Credentials{}, time.Time{}, fmt.Errorf("IMDS token 获取失败: %w", err)
	}
	tokenHeader := map[string]string{"X-aws-ec2-metadata-token": token}
	roles, err := readS3MetadataText(requestCtx, http.MethodGet, endpoint+"/latest/meta-data/iam/security-credentials/", tokenHeader)
	if err != nil {
		return s3Credentials{}, time.Time{}, fmt.Errorf("IMDS role 获取失败: %w", err)
	}
	roleName := strings.TrimSpace(strings.Split(roles, "\n")[0])
	if roleName == "" {
		return s3Credentials{}, time.Time{}, gerror.New("IMDS role 为空")
	}
	return fetchS3CredentialJSON(requestCtx, endpoint+"/latest/meta-data/iam/security-credentials/"+url.PathEscape(roleName), tokenHeader)
}

func readS3MetadataText(ctx context.Context, method, uri string, headers map[string]string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, method, uri, nil)
	if err != nil {
		return "", err
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", errors.New(resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, s3MetadataResponseMaxBytes))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}

// fetchS3CredentialJSON 读取容器端点或 IMDS 返回的临时凭据和过期时间；没有过期时间时返回零值，由缓存使用默认时长。
func fetchS3CredentialJSON(ctx context.Context, uri string, headers map[string]string) (s3Credentials, time.Time, error) {
	requestCtx, cancel := context.WithTimeout(ctx, s3CredentialRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, uri, nil)
	if err != nil {
		return s3Credentials{}, time.Time{}, err
	}
	for key, value := range headers {
		if strings.TrimSpace(value) != "" {
			req.Header.Set(key, value)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return s3Credentials{}, time.Time{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return s3Credentials{}, time.Time{}, fmt.Errorf("S3 临时凭证获取失败: %s", resp.Status)
	}
	var body awsCredentialResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, s3CredentialResponseMaxBytes)).Decode(&body); err != nil {
		return s3Credentials{}, time.Time{}, fmt.Errorf("S3 临时凭证响应无法解析: %w", err)
	}
	creds := s3Credentials{
		AccessKey:    strings.TrimSpace(body.AccessKeyID),
		SecretKey:    strings.TrimSpace(body.SecretAccessKey),
		SessionToken: strings.TrimSpace(body.Token),
	}
	if creds.AccessKey == "" || creds.SecretKey == "" {
		return s3Credentials{}, time.Time{}, gerror.New("S3 临时凭证响应缺少 AccessKey 或 SecretKey")
	}
	var expiresAt time.Time
	if expiration := strings.TrimSpace(body.Expiration); expiration != "" {
		if expiresAt, err = time.Parse(time.RFC3339, expiration); err != nil {
			return s3Credentials{}, time.Time{}, gerror.New("S3 临时凭证的过期时间格式无效")
		}
	}
	return creds, expiresAt, nil
}
