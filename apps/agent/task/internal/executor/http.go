package executor

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"vogo-task-agent/internal/protocol"
)

type HTTPOptions struct {
	Timeout          time.Duration
	MaxResponseBytes int64
	AllowedCIDRs     []string
	Resolver         resolver
	RoundTripper     http.RoundTripper
	Runtime          RuntimeLimits
	Secrets          map[string]string
}

type HTTPPayload struct {
	URL           string            `json:"url"`
	Method        string            `json:"method,omitempty"`
	Headers       map[string]string `json:"headers,omitempty"`
	Body          string            `json:"body,omitempty"`
	SecretHeaders map[string]string `json:"secretHeaders,omitempty"`
}

type httpHandler struct {
	client           *http.Client
	resolver         resolver
	allowed          []*net.IPNet
	maxResponseBytes int64
	runtime          RuntimeLimits
	secrets          map[string]string
}

func NewHTTPHandler(options HTTPOptions) (Handler, error) {
	if options.Timeout <= 0 {
		options.Timeout = 30 * time.Second
	}
	if options.MaxResponseBytes <= 0 {
		options.MaxResponseBytes = 1024 * 1024
	}
	if options.Resolver == nil {
		options.Resolver = net.DefaultResolver
	}
	handler := &httpHandler{
		resolver: options.Resolver, maxResponseBytes: options.MaxResponseBytes,
		runtime: normalizeRuntimeLimits(options.Runtime), secrets: cloneSecrets(options.Secrets),
	}
	for _, raw := range options.AllowedCIDRs {
		_, network, err := net.ParseCIDR(strings.TrimSpace(raw))
		if err != nil {
			return nil, fmt.Errorf("parse allowed CIDR %q: %w", raw, err)
		}
		handler.allowed = append(handler.allowed, network)
	}
	var transport http.RoundTripper = options.RoundTripper
	if transport == nil {
		secureTransport := &http.Transport{
			Proxy:                 nil,
			TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
			ForceAttemptHTTP2:     true,
			ResponseHeaderTimeout: options.Timeout,
		}
		secureTransport.DialContext = handler.dialContext
		transport = secureTransport
	}
	handler.client = &http.Client{
		Transport: transport,
		Timeout:   options.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return handler.validateTarget(req.Context(), req.URL)
		},
	}
	return handler, nil
}

func (h *httpHandler) Run(ctx context.Context, task protocol.TaskSpec, logger Logger) Result {
	if len(task.Payload) > h.runtime.MaxPayloadBytes {
		return Result{ExitCode: -1, Error: "task payload exceeds the configured runtime limit"}
	}
	shardIndex, shardTotal, err := taskShardCoordinates(task)
	if err != nil {
		return Result{ExitCode: -1, Error: err.Error()}
	}
	var payload HTTPPayload
	if err := json.Unmarshal(task.Payload, &payload); err != nil {
		return Result{ExitCode: -1, Error: fmt.Sprintf("decode HTTP payload: %v", err)}
	}
	target, err := url.Parse(strings.TrimSpace(payload.URL))
	if err != nil {
		return Result{ExitCode: -1, Error: fmt.Sprintf("parse HTTP URL: %v", err)}
	}
	if err := h.validateTarget(ctx, target); err != nil {
		return Result{ExitCode: -1, Error: err.Error()}
	}
	method := strings.ToUpper(strings.TrimSpace(payload.Method))
	if method == "" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), strings.NewReader(payload.Body))
	if err != nil {
		return Result{ExitCode: -1, Error: fmt.Sprintf("build HTTP request: %v", err)}
	}
	for key, value := range payload.Headers {
		lower := strings.ToLower(strings.TrimSpace(key))
		if lower == "host" || lower == "connection" || lower == "proxy-authorization" ||
			lower == "x-vogo-shard-index" || lower == "x-vogo-shard-total" {
			return Result{ExitCode: -1, Error: fmt.Sprintf("HTTP header %q is not allowed", key)}
		}
		req.Header.Set(key, value)
	}
	for key, secretKey := range payload.SecretHeaders {
		lower := strings.ToLower(strings.TrimSpace(key))
		if lower == "host" || lower == "connection" || lower == "proxy-authorization" ||
			lower == "x-vogo-shard-index" || lower == "x-vogo-shard-total" {
			return Result{ExitCode: -1, Error: fmt.Sprintf("HTTP header %q is not allowed", key)}
		}
		if req.Header.Get(key) != "" {
			return Result{ExitCode: -1, Error: "HTTP plain and secret headers contain the same header"}
		}
		value, exists := h.secrets[strings.TrimSpace(secretKey)]
		if !exists || strings.ContainsAny(value, "\r\n") {
			return Result{ExitCode: -1, Error: "requested runtime secret is unavailable"}
		}
		req.Header.Set(key, value)
	}
	req.Header.Set("X-Vogo-Shard-Index", strconv.Itoa(shardIndex))
	req.Header.Set("X-Vogo-Shard-Total", strconv.Itoa(shardTotal))
	response, err := h.client.Do(req)
	if err != nil {
		return Result{ExitCode: -1, Error: fmt.Sprintf("execute HTTP request: %v", safeHTTPError(err)), Retryable: true}
	}
	defer response.Body.Close()
	raw, readErr := io.ReadAll(io.LimitReader(response.Body, h.maxResponseBytes+1))
	if readErr != nil {
		return Result{ExitCode: -1, Error: fmt.Sprintf("read HTTP response: %v", readErr), Retryable: true}
	}
	truncated := int64(len(raw)) > h.maxResponseBytes
	if truncated {
		raw = raw[:h.maxResponseBytes]
	}
	if logger != nil && len(raw) > 0 {
		_ = logger.Write(protocol.StreamStdout, raw)
	}
	result := Result{ExitCode: response.StatusCode, Output: string(raw), OutputTruncated: truncated}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		result.Error = "HTTP request returned " + response.Status
		result.Retryable = response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500
	}
	return result
}

func safeHTTPError(err error) error {
	var requestError *url.Error
	if errors.As(err, &requestError) && requestError.Err != nil {
		// url.Error includes the complete task-supplied URL, whose query may
		// contain credentials. Preserve the underlying third-party error while
		// excluding that untrusted URL from logs and completion records.
		return requestError.Err
	}
	return err
}

func (h *httpHandler) validateTarget(ctx context.Context, target *url.URL) error {
	if target == nil || (target.Scheme != "http" && target.Scheme != "https") {
		return errors.New("HTTP target must use http or https")
	}
	if target.User != nil {
		return errors.New("HTTP target must not contain user credentials")
	}
	host := strings.TrimSpace(target.Hostname())
	if host == "" {
		return errors.New("HTTP target host is required")
	}
	addresses, err := h.resolve(ctx, host)
	if err != nil {
		return err
	}
	for _, ip := range addresses {
		if err := h.validateIP(ip); err != nil {
			return err
		}
	}
	return nil
}

func (h *httpHandler) dialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("split HTTP target address: %w", err)
	}
	addresses, err := h.resolve(ctx, host)
	if err != nil {
		return nil, err
	}
	for _, ip := range addresses {
		if err := h.validateIP(ip); err != nil {
			return nil, err
		}
	}
	dialer := net.Dialer{}
	var lastErr error
	for _, ip := range addresses {
		conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	return nil, lastErr
}

func (h *httpHandler) resolve(ctx context.Context, host string) ([]net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		return []net.IP{ip}, nil
	}
	items, err := h.resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve HTTP target: %w", err)
	}
	if len(items) == 0 {
		return nil, errors.New("HTTP target resolved to no addresses")
	}
	result := make([]net.IP, 0, len(items))
	for _, item := range items {
		result = append(result, item.IP)
	}
	return result, nil
}

func (h *httpHandler) validateIP(ip net.IP) error {
	if ip == nil {
		return errors.New("HTTP target resolved to an invalid address")
	}
	for _, network := range neverAllowedNetworks {
		if network.Contains(ip) {
			return fmt.Errorf("HTTP target address %s is not allowed", ip.String())
		}
	}
	for _, network := range h.allowed {
		if network.Contains(ip) {
			return nil
		}
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || !ip.IsGlobalUnicast() || specialUseIP(ip) {
		return fmt.Errorf("HTTP target address %s is not allowed", ip.String())
	}
	return nil
}

// neverAllowedNetworks 是任何 allowedCidrs 都不能放开的地址，与服务端出站策略（outboundhttp 的 neverAllowedPrefixes）中
// 嵌入或转换 IPv4、以及保留不用的网段一致：NAT64（64:ff9b::/96、64:ff9b:1::/48）、6to4（2002::/16）、Teredo 等
// （2001::/23）把内网 IPv4 嵌在 IPv6 里，Go 的 IsPrivate 认不出来；0.0.0.0/8、240.0.0.0/4、::/128、100::/64 不是合法目标。
// 回环和链路本地地址仍可由 allowedCidrs 显式放开，用于调用本机服务。
var neverAllowedNetworks = mustNetworks(
	"0.0.0.0/8",
	"240.0.0.0/4",
	"::/128",
	"64:ff9b::/96",
	"64:ff9b:1::/48",
	"100::/64",
	"2001::/23",
	"2002::/16",
)

var blockedNetworks = mustNetworks(
	"100.64.0.0/10",
	"192.0.0.0/24",
	"192.0.2.0/24",
	"198.18.0.0/15",
	"198.51.100.0/24",
	"203.0.113.0/24",
	"2001:db8::/32",
)

func specialUseIP(ip net.IP) bool {
	for _, network := range blockedNetworks {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func mustNetworks(items ...string) []*net.IPNet {
	result := make([]*net.IPNet, 0, len(items))
	for _, item := range items {
		_, network, err := net.ParseCIDR(item)
		if err != nil {
			panic(err)
		}
		result = append(result, network)
	}
	return result
}
