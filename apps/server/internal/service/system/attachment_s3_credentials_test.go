package system

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"vogo/utility"
)

// clearS3StaticCredentialEnv 让凭据解析跳过环境变量，走云上角色。
func clearS3StaticCredentialEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", "AWS_CONTAINER_CREDENTIALS_RELATIVE_URI", "AWS_CONTAINER_AUTHORIZATION_TOKEN"} {
		t.Setenv(name, "")
	}
}

func writeAWSCredentialJSON(w http.ResponseWriter, accessKey string, expiration time.Time) {
	body := map[string]string{"AccessKeyId": accessKey, "SecretAccessKey": "secret-" + accessKey, "Token": "token-" + accessKey}
	if !expiration.IsZero() {
		body["Expiration"] = expiration.UTC().Format(time.RFC3339)
	}
	_ = json.NewEncoder(w).Encode(body)
}

// 云上角色的临时凭据跨请求复用：同一存储配置连续签名、上传、删除只向凭据端点取一次。
func TestS3RoleCredentialsAreReusedAcrossRequests(t *testing.T) {
	clearS3StaticCredentialEnv(t)
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		writeAWSCredentialJSON(w, "role-key", time.Now().Add(time.Hour))
	}))
	defer server.Close()
	t.Setenv("AWS_CONTAINER_CREDENTIALS_FULL_URI", server.URL)

	config := storageConfig{Id: utility.GenID(), Driver: "s3"}
	for i := 0; i < 5; i++ {
		creds, err := credentialsForStorage(context.Background(), config)
		if err != nil {
			t.Fatalf("resolve role credentials: %v", err)
		}
		if creds.AccessKey != "role-key" || creds.SessionToken != "token-role-key" {
			t.Fatalf("unexpected role credentials for access key %q", creds.AccessKey)
		}
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("credential endpoint was called %d times for 5 requests, want 1", got)
	}
}

// fakeIMDS 模拟 IMDSv2：PUT 换会话令牌，带令牌才能取角色名和该角色的临时凭据。
type fakeIMDS struct {
	server      *httptest.Server
	credentials atomic.Int32
	failing     atomic.Bool
	expiresIn   time.Duration
	delay       time.Duration
}

func newFakeIMDS(t *testing.T, expiresIn time.Duration) *fakeIMDS {
	t.Helper()
	imds := &fakeIMDS{expiresIn: expiresIn}
	imds.server = httptest.NewServer(http.HandlerFunc(imds.serve))
	t.Cleanup(imds.server.Close)
	return imds
}

func (f *fakeIMDS) serve(w http.ResponseWriter, r *http.Request) {
	if f.failing.Load() {
		http.Error(w, "throttled", http.StatusTooManyRequests)
		return
	}
	if r.Method == http.MethodPut && r.URL.Path == "/latest/api/token" {
		_, _ = w.Write([]byte("session-token"))
		return
	}
	if r.Header.Get("X-aws-ec2-metadata-token") != "session-token" {
		http.Error(w, "missing token", http.StatusUnauthorized)
		return
	}
	switch r.URL.Path {
	case "/latest/meta-data/iam/security-credentials/":
		_, _ = w.Write([]byte("app-role\n"))
	case "/latest/meta-data/iam/security-credentials/app-role":
		time.Sleep(f.delay)
		count := f.credentials.Add(1)
		var expiration time.Time
		if f.expiresIn > 0 {
			expiration = time.Now().Add(f.expiresIn)
		}
		writeAWSCredentialJSON(w, "role-key-"+strconv.Itoa(int(count)), expiration)
	default:
		http.NotFound(w, r)
	}
}

// testClock 是可手动推进的时钟，过期和刷新判断都以它为准。
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// newIMDSCredentialCache 返回走 fake IMDS 的凭据缓存；IMDS 返回的过期时间换算到测试时钟上。
func newIMDSCredentialCache(imds *fakeIMDS, clock *testClock) *s3RoleCredentialCache {
	return newS3RoleCredentialCache(func(ctx context.Context) (s3Credentials, time.Time, error) {
		creds, expiresAt, err := s3CredentialsFromIMDS(ctx, imds.server.URL)
		if err != nil || expiresAt.IsZero() {
			return creds, expiresAt, err
		}
		return creds, clock.Now().Add(imds.expiresIn), nil
	}, clock.Now)
}

// 并发请求合并为一次 IMDS 获取，之后的请求直接使用缓存。
func TestS3IMDSCredentialsAreFetchedOnceForConcurrentRequests(t *testing.T) {
	imds := newFakeIMDS(t, time.Hour)
	imds.delay = 50 * time.Millisecond
	cache := newIMDSCredentialCache(imds, &testClock{now: time.Now()})

	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			creds, err := cache.get(context.Background(), 7)
			if err == nil && creds.AccessKey != "role-key-1" {
				err = fmt.Errorf("unexpected access key %q", creds.AccessKey)
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := cache.get(context.Background(), 7); err != nil {
		t.Fatal(err)
	}
	if got := imds.credentials.Load(); got != 1 {
		t.Fatalf("IMDS credentials were fetched %d times, want 1", got)
	}
}

// 到期前 5 分钟内刷新；刷新失败时继续使用未过期的旧凭据，并在重试间隔内不再请求；旧凭据过期后报错。
func TestS3RoleCredentialsRefreshEarlyAndSurviveRefreshFailures(t *testing.T) {
	imds := newFakeIMDS(t, time.Hour)
	clock := &testClock{now: time.Now()}
	cache := newIMDSCredentialCache(imds, clock)
	get := func() (s3Credentials, error) { return cache.get(context.Background(), 9) }

	if _, err := get(); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Hour - s3RoleCredentialRefreshBefore - time.Minute)
	if creds, err := get(); err != nil || creds.AccessKey != "role-key-1" || imds.credentials.Load() != 1 {
		t.Fatalf("credentials outside the refresh window must come from the cache, got %q, %v, fetches=%d", creds.AccessKey, err, imds.credentials.Load())
	}
	clock.Advance(2 * time.Minute)
	if creds, err := get(); err != nil || creds.AccessKey != "role-key-2" {
		t.Fatalf("credentials within %s of expiry must be refreshed, got %q, %v", s3RoleCredentialRefreshBefore, creds.AccessKey, err)
	}

	clock.Advance(time.Hour - s3RoleCredentialRefreshBefore + time.Minute)
	imds.failing.Store(true)
	if creds, err := get(); err != nil || creds.AccessKey != "role-key-2" {
		t.Fatalf("a failed refresh must keep serving unexpired credentials, got %q, %v", creds.AccessKey, err)
	}
	fetches := imds.credentials.Load()
	imds.failing.Store(false)
	if creds, err := get(); err != nil || creds.AccessKey != "role-key-2" || imds.credentials.Load() != fetches {
		t.Fatalf("no refresh may be attempted within %s of a failure, got %q, %v", s3RoleCredentialRetryInterval, creds.AccessKey, err)
	}
	clock.Advance(s3RoleCredentialRetryInterval)
	if creds, err := get(); err != nil || creds.AccessKey != "role-key-3" {
		t.Fatalf("the refresh must be retried after %s, got %q, %v", s3RoleCredentialRetryInterval, creds.AccessKey, err)
	}

	clock.Advance(time.Hour)
	imds.failing.Store(true)
	if _, err := get(); err == nil {
		t.Fatal("expired credentials must not be served when the refresh fails")
	}
}

// 缓存按存储配置区分：两个存储配置各自获取，互不复用；未保存的配置不缓存。
func TestS3RoleCredentialCacheIsKeyedByStorageConfig(t *testing.T) {
	imds := newFakeIMDS(t, time.Hour)
	cache := newIMDSCredentialCache(imds, &testClock{now: time.Now()})

	for _, step := range []struct {
		storageID int64
		want      string
	}{{1, "role-key-1"}, {2, "role-key-2"}, {1, "role-key-1"}, {2, "role-key-2"}, {0, "role-key-3"}, {0, "role-key-4"}} {
		creds, err := cache.get(context.Background(), step.storageID)
		if err != nil || creds.AccessKey != step.want {
			t.Fatalf("storage %d: got %q, %v, want %q", step.storageID, creds.AccessKey, err, step.want)
		}
	}
}

// 凭据端点没有返回过期时间时按默认时长缓存。
func TestS3RoleCredentialsWithoutExpirationUseTheDefaultTTL(t *testing.T) {
	imds := newFakeIMDS(t, 0)
	clock := &testClock{now: time.Now()}
	cache := newIMDSCredentialCache(imds, clock)
	get := func() string {
		creds, err := cache.get(context.Background(), 3)
		if err != nil {
			t.Fatal(err)
		}
		return creds.AccessKey
	}
	get()
	clock.Advance(s3RoleCredentialDefaultTTL - s3RoleCredentialRefreshBefore - time.Second)
	if got := get(); got != "role-key-1" {
		t.Fatalf("credentials without expiration must be cached, got %q", got)
	}
	clock.Advance(2 * time.Second)
	if got := get(); got != "role-key-2" {
		t.Fatalf("credentials without expiration must be refreshed after the default TTL, got %q", got)
	}
}
