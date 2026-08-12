package client

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"vogo-agent/internal/config"
	"vogo-agent/internal/protocol"
)

const maxResponseBytes = 4 * 1024 * 1024

type Client struct {
	baseURL    *url.URL
	httpClient *http.Client
	token      func() (string, error)
}

type schedulerHTTPError struct {
	statusCode int
	status     string
	body       string
}

func (e *schedulerHTTPError) Error() string {
	return fmt.Sprintf("scheduler returned %s: %s", e.status, e.body)
}

func (e *schedulerHTTPError) Permanent() bool {
	if e.statusCode < 400 || e.statusCode >= 500 {
		return false
	}
	switch e.statusCode {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusProxyAuthRequired,
		http.StatusRequestTimeout, http.StatusTooEarly, http.StatusTooManyRequests:
		return false
	default:
		return true
	}
}

func New(cfg config.ServerConfig) (*Client, error) {
	baseURL, err := url.Parse(strings.TrimRight(strings.TrimSpace(cfg.URL), "/"))
	if err != nil || baseURL.Host == "" || (baseURL.Scheme != "http" && baseURL.Scheme != "https") {
		return nil, errors.New("server URL must be an absolute HTTP(S) URL")
	}
	tlsConfig, err := buildTLSConfig(cfg.TLS)
	if err != nil {
		return nil, err
	}
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = 35 * time.Second
	}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		TLSClientConfig:       tlsConfig,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: cfg.RequestTimeout,
	}
	return &Client{
		baseURL:    baseURL,
		httpClient: &http.Client{Transport: transport, Timeout: cfg.RequestTimeout},
		token:      serverTokenProvider(cfg),
	}, nil
}

func (c *Client) Register(ctx context.Context, request protocol.RegisterRequest) (protocol.RegisterResponse, error) {
	var response protocol.RegisterResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/job/v1/agent/register", request, &response, "register:"+request.AgentID)
	return response, err
}

func (c *Client) Heartbeat(ctx context.Context, request protocol.HeartbeatRequest) (protocol.HeartbeatResponse, error) {
	var response protocol.HeartbeatResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/job/v1/agent/heartbeat", request, &response, "")
	return response, err
}

func (c *Client) Pull(ctx context.Context, request protocol.PullRequest) (protocol.PullResponse, error) {
	var response protocol.PullResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/job/v1/agent/poll", request, &response, "")
	return response, err
}

func (c *Client) Start(ctx context.Context, request protocol.StartRequest) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/job/v1/agent/start", request, nil, mutationKey("start", request.AttemptID, request.LeaseToken))
}

func (c *Client) Renew(ctx context.Context, request protocol.RenewRequest) (protocol.RenewResponse, error) {
	var response protocol.RenewResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/job/v1/agent/renew", request, &response, "")
	return response, err
}

func (c *Client) UploadLogs(ctx context.Context, request protocol.LogsRequest) error {
	key := "logs:" + request.AgentID
	if len(request.Chunks) > 0 {
		last := request.Chunks[len(request.Chunks)-1]
		key = mutationKey(fmt.Sprintf("logs:%d", last.Seq), last.AttemptID, last.LeaseToken)
	}
	return c.doJSON(ctx, http.MethodPost, "/api/v1/job/v1/agent/logs", request, nil, key)
}

func (c *Client) Complete(ctx context.Context, request protocol.CompleteRequest) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/job/v1/agent/complete", request, nil, mutationKey("complete", request.AttemptID, request.LeaseToken))
}

func (c *Client) AckCommand(ctx context.Context, request protocol.CommandAckRequest) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/job/v1/agent/command", request, nil, "command-ack:"+request.CommandID)
}

func (c *Client) doJSON(ctx context.Context, method, path string, input, output any, idempotencyKey string) error {
	raw, err := json.Marshal(input)
	if err != nil {
		return fmt.Errorf("encode request: %w", err)
	}
	target := *c.baseURL
	target.Path = strings.TrimRight(c.baseURL.Path, "/") + path
	target.RawQuery = ""
	target.Fragment = ""
	request, err := http.NewRequestWithContext(ctx, method, target.String(), bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	token, err := c.token()
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Agent-Protocol-Version", protocol.Version)
	request.Header.Set("X-Request-Id", requestID())
	if idempotencyKey != "" {
		request.Header.Set("Idempotency-Key", idempotencyKey)
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 64*1024))
		return &schedulerHTTPError{
			statusCode: response.StatusCode,
			status:     response.Status,
			body:       strings.TrimSpace(string(body)),
		}
	}
	rawResponse, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if len(rawResponse) > maxResponseBytes {
		return errors.New("scheduler response exceeds size limit")
	}
	if len(bytes.TrimSpace(rawResponse)) == 0 {
		if output == nil {
			return nil
		}
		return errors.New("scheduler response is empty")
	}
	var fields map[string]json.RawMessage
	if err := decodeStrict(rawResponse, &fields); err == nil {
		data, hasData := fields["data"]
		codeRaw, hasCode := fields["code"]
		if hasData && hasCode {
			var code int
			if err := json.Unmarshal(codeRaw, &code); err != nil {
				return fmt.Errorf("decode response code: %w", err)
			}
			if code != 0 {
				var message string
				_ = json.Unmarshal(fields["message"], &message)
				return fmt.Errorf("scheduler application error %d: %s", code, message)
			}
			if output == nil {
				return nil
			}
			if string(data) == "null" {
				return errors.New("scheduler response data is null")
			}
			if err := decodeStrict(data, output); err != nil {
				return fmt.Errorf("decode response data: %w", err)
			}
			return nil
		}
	}
	if output == nil {
		var ignored any
		if err := decodeStrict(rawResponse, &ignored); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
		return nil
	}
	if err := decodeStrict(rawResponse, output); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

func decodeStrict(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("trailing JSON value")
		}
		return err
	}
	return nil
}

func buildTLSConfig(cfg config.TLSConfig) (*tls.Config, error) {
	tlsConfig := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		ServerName:         strings.TrimSpace(cfg.ServerName),
		InsecureSkipVerify: cfg.InsecureSkipVerify,
	}
	if cfg.CAFile != "" {
		rootCAs, err := x509.SystemCertPool()
		if err != nil || rootCAs == nil {
			rootCAs = x509.NewCertPool()
		}
		raw, err := os.ReadFile(cfg.CAFile)
		if err != nil {
			return nil, fmt.Errorf("read TLS CA file: %w", err)
		}
		if !rootCAs.AppendCertsFromPEM(raw) {
			return nil, errors.New("TLS CA file contains no certificates")
		}
		tlsConfig.RootCAs = rootCAs
	}
	if (cfg.CertFile == "") != (cfg.KeyFile == "") {
		return nil, errors.New("TLS client certificate and key must be configured together")
	}
	if cfg.CertFile != "" {
		certificate, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("load TLS client certificate: %w", err)
		}
		tlsConfig.Certificates = []tls.Certificate{certificate}
	}
	return tlsConfig, nil
}

func serverTokenProvider(cfg config.ServerConfig) func() (string, error) {
	inline := strings.TrimSpace(cfg.BearerToken)
	path := strings.TrimSpace(cfg.BearerTokenFile)
	return func() (string, error) {
		if path == "" {
			if inline == "" {
				return "", errors.New("bearer token is empty")
			}
			return inline, nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read bearer token file: %w", err)
		}
		token := strings.TrimSpace(string(raw))
		if token == "" {
			return "", errors.New("bearer token file is empty")
		}
		return token, nil
	}
}

func requestID() string {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(raw)
}

func mutationKey(action, attemptID, leaseToken string) string {
	sum := sha256.Sum256([]byte(attemptID + "\x00" + leaseToken))
	return fmt.Sprintf("%s:%x", action, sum[:])
}
