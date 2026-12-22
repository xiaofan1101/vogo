package executor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"vogo-task-agent/internal/protocol"
	"vogo-task-agent/scripts"
)

type Logger interface {
	Write(stream string, data []byte) error
}

type DiscardLogger struct{}

func (DiscardLogger) Write(string, []byte) error { return nil }

type Result struct {
	ExitCode        int
	Output          string
	OutputTruncated bool
	Error           string
	Retryable       bool
}

type Handler interface {
	Run(ctx context.Context, task protocol.TaskSpec, logger Logger) Result
}

type Registry struct {
	mu           sync.RWMutex
	handlers     map[string]Handler
	base         RegistryOptions
	configurable bool
}

// RegistryOptions 是打包进程序的执行设置。Server 下发的远程配置只能在这个范围内收窄（见 Reconfigure）。
type RegistryOptions struct {
	// Enabled 是启用的任务类型：http、python、go。
	Enabled []string
	Scripts ScriptOptions
	HTTP    HTTPOptions
	Runtime RuntimeLimits
}

type RuntimeLimits struct {
	MaxExecutionSeconds int
	MaxPayloadBytes     int
}

type RemoteHTTPConfiguration struct {
	Timeout          *time.Duration
	MaxResponseBytes *int64
	AllowedCIDRs     *[]string
}

// RemoteConfiguration contains the intentionally hot-reloadable Task Agent
// policy. Omitted pointers restore the immutable packaged base value on each
// Server revision.
type RemoteConfiguration struct {
	Enabled        *[]string
	MaxOutputBytes *int
	KillGrace      *time.Duration
	HTTP           *RemoteHTTPConfiguration
	Runtime        *RuntimeLimits
}

// catalogHandler 是带内置脚本清单的任务类型（python、go）。
type catalogHandler interface {
	Catalog() []scripts.Spec
}

func NewEmptyRegistry() *Registry {
	return &Registry{handlers: make(map[string]Handler)}
}

func NewRegistry(options RegistryOptions) (*Registry, error) {
	options = normalizeRegistryOptions(options)
	handlers, err := buildHandlers(options)
	if err != nil {
		return nil, err
	}
	return &Registry{handlers: handlers, base: cloneRegistryOptions(options), configurable: true}, nil
}

func normalizeRegistryOptions(options RegistryOptions) RegistryOptions {
	if options.Scripts.MaxOutputBytes <= 0 {
		options.Scripts.MaxOutputBytes = 256 * 1024
	}
	if options.Scripts.KillGrace <= 0 {
		options.Scripts.KillGrace = 2 * time.Second
	}
	options.Runtime = normalizeRuntimeLimits(options.Runtime)
	options = cloneRegistryOptions(options)
	options.HTTP.Runtime = options.Runtime
	return options
}

func buildHandlers(options RegistryOptions) (map[string]Handler, error) {
	handlers := make(map[string]Handler)
	for _, name := range options.Enabled {
		name = strings.ToLower(strings.TrimSpace(name))
		var handler Handler
		var err error
		switch name {
		case "http":
			handler, err = NewHTTPHandler(options.HTTP)
		case scripts.TypePython, scripts.TypeGo:
			handler, err = newScriptHandler(name, options.Scripts)
		default:
			return nil, fmt.Errorf("unsupported handler %q", name)
		}
		if err != nil {
			return nil, err
		}
		handlers[name] = &limitedHandler{handler: handler, limits: options.Runtime}
	}
	if len(handlers) == 0 {
		return nil, errors.New("no handlers enabled")
	}
	return handlers, nil
}

func (r *Registry) Register(name string, handler Handler) {
	if r == nil || handler == nil {
		return
	}
	r.mu.Lock()
	r.handlers[strings.ToLower(strings.TrimSpace(name))] = handler
	r.mu.Unlock()
}

func (r *Registry) Get(name string) (Handler, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	handler, ok := r.handlers[strings.ToLower(strings.TrimSpace(name))]
	r.mu.RUnlock()
	return handler, ok
}

func (r *Registry) Capabilities() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]string, 0, len(r.handlers))
	for name := range r.handlers {
		items = append(items, name)
	}
	sort.Strings(items)
	return items
}

// Scripts 返回启用的任务类型里可用的内置脚本说明，Agent 注册时报给 Server。
func (r *Registry) Scripts() []scripts.Spec {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]scripts.Spec, 0)
	for _, name := range []string{scripts.TypeGo, scripts.TypePython} {
		handler, ok := r.handlers[name]
		if !ok {
			continue
		}
		if limited, ok := handler.(*limitedHandler); ok {
			handler = limited.handler
		}
		if catalog, ok := handler.(catalogHandler); ok {
			result = append(result, catalog.Catalog()...)
		}
	}
	return result
}

func (r *Registry) Reconfigure(remote RemoteConfiguration) error {
	if r == nil || !r.configurable {
		return errors.New("handler registry does not support remote configuration")
	}
	options := cloneRegistryOptions(r.base)
	if remote.Enabled != nil {
		options.Enabled = append([]string(nil), (*remote.Enabled)...)
		if !stringSubset(options.Enabled, r.base.Enabled) {
			return errors.New("remote handlers.enabled must be a subset of the packaged handlers")
		}
	}
	if remote.MaxOutputBytes != nil {
		if *remote.MaxOutputBytes <= 0 || *remote.MaxOutputBytes > r.base.Scripts.MaxOutputBytes {
			return errors.New("remote handlers.maxOutputBytes must be positive and not exceed the packaged limit")
		}
		options.Scripts.MaxOutputBytes = *remote.MaxOutputBytes
	}
	if remote.KillGrace != nil {
		if *remote.KillGrace <= 0 || *remote.KillGrace > r.base.Scripts.KillGrace {
			return errors.New("remote handlers.killGraceSeconds must be positive and not exceed the packaged limit")
		}
		options.Scripts.KillGrace = *remote.KillGrace
	}
	if remote.HTTP != nil {
		if remote.HTTP.Timeout != nil {
			if *remote.HTTP.Timeout <= 0 || *remote.HTTP.Timeout > normalizedHTTPTimeout(r.base.HTTP.Timeout) {
				return errors.New("remote http.timeoutSeconds must be positive and not exceed the packaged limit")
			}
			options.HTTP.Timeout = *remote.HTTP.Timeout
		}
		if remote.HTTP.MaxResponseBytes != nil {
			if *remote.HTTP.MaxResponseBytes <= 0 || *remote.HTTP.MaxResponseBytes > normalizedHTTPResponseBytes(r.base.HTTP.MaxResponseBytes) {
				return errors.New("remote http.maxResponseBytes must be positive and not exceed the packaged limit")
			}
			options.HTTP.MaxResponseBytes = *remote.HTTP.MaxResponseBytes
		}
		if remote.HTTP.AllowedCIDRs != nil {
			options.HTTP.AllowedCIDRs = append([]string(nil), (*remote.HTTP.AllowedCIDRs)...)
		}
	}
	if remote.Runtime != nil {
		limits, err := mergeRuntimeLimits(r.base.Runtime, *remote.Runtime)
		if err != nil {
			return err
		}
		options.Runtime = limits
	}
	options.HTTP.Runtime = options.Runtime
	handlers, err := buildHandlers(options)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.handlers = handlers
	r.mu.Unlock()
	return nil
}

func (r *Registry) SupportsRemoteConfiguration() bool {
	return r != nil && r.configurable
}

// ValidateImmutableSettings 拒绝远程配置里改不了的项：连接、身份、数据目录和内置脚本范围只来自打包进程序的配置。
func (r *Registry) ValidateImmutableSettings(settings map[string]any) error {
	for _, key := range []string{"server", "tls", "tenantId", "environment", "machineId", "agentId", "dataDir", "scripts", "logger"} {
		if _, exists := settings[key]; exists {
			return fmt.Errorf("remote setting %q is immutable and requires an Agent restart or rebuild", key)
		}
	}
	return nil
}

type limitedHandler struct {
	handler Handler
	limits  RuntimeLimits
}

func (h *limitedHandler) Run(ctx context.Context, task protocol.TaskSpec, logger Logger) Result {
	if len(task.Payload) > h.limits.MaxPayloadBytes {
		return Result{ExitCode: -1, Error: "task payload exceeds the configured runtime limit"}
	}
	if h.limits.MaxExecutionSeconds <= 0 {
		return h.handler.Run(ctx, task, logger)
	}
	limited, cancel := context.WithTimeout(ctx, time.Duration(h.limits.MaxExecutionSeconds)*time.Second)
	defer cancel()
	return h.handler.Run(limited, task, logger)
}

func normalizeRuntimeLimits(limits RuntimeLimits) RuntimeLimits {
	if limits.MaxExecutionSeconds <= 0 {
		limits.MaxExecutionSeconds = 24 * 60 * 60
	}
	if limits.MaxPayloadBytes <= 0 {
		limits.MaxPayloadBytes = 4 * 1024 * 1024
	}
	return limits
}

func mergeRuntimeLimits(base, remote RuntimeLimits) (RuntimeLimits, error) {
	result := base
	values := []struct {
		name   string
		remote int
		base   int
		apply  func(int)
	}{
		{"runtime.maxExecutionSeconds", remote.MaxExecutionSeconds, base.MaxExecutionSeconds, func(value int) { result.MaxExecutionSeconds = value }},
		{"runtime.maxPayloadBytes", remote.MaxPayloadBytes, base.MaxPayloadBytes, func(value int) { result.MaxPayloadBytes = value }},
	}
	for _, item := range values {
		if item.remote == 0 {
			continue
		}
		if item.remote < 0 || item.remote > item.base {
			return RuntimeLimits{}, fmt.Errorf("remote %s must be positive and not exceed the packaged limit", item.name)
		}
		item.apply(item.remote)
	}
	return result, nil
}

func cloneRegistryOptions(options RegistryOptions) RegistryOptions {
	options.Enabled = append([]string(nil), options.Enabled...)
	options.Scripts.Scripts = append([]string(nil), options.Scripts.Scripts...)
	options.HTTP.AllowedCIDRs = append([]string(nil), options.HTTP.AllowedCIDRs...)
	return options
}

func stringSubset(values, allowed []string) bool {
	set := make(map[string]struct{}, len(allowed))
	for _, value := range allowed {
		set[strings.ToLower(strings.TrimSpace(value))] = struct{}{}
	}
	for _, value := range values {
		if _, ok := set[strings.ToLower(strings.TrimSpace(value))]; !ok {
			return false
		}
	}
	return true
}

func normalizedHTTPTimeout(value time.Duration) time.Duration {
	if value <= 0 {
		return 30 * time.Second
	}
	return value
}

func normalizedHTTPResponseBytes(value int64) int64 {
	if value <= 0 {
		return 1024 * 1024
	}
	return value
}

type resolver interface {
	LookupIPAddr(context.Context, string) ([]net.IPAddr, error)
}

func taskShardCoordinates(task protocol.TaskSpec) (index, total int, err error) {
	if task.ShardTotal == 0 && task.ShardIndex == 0 {
		return 0, 1, nil
	}
	if task.ShardTotal < 1 || task.ShardIndex < 0 || task.ShardIndex >= task.ShardTotal {
		return 0, 0, errors.New("invalid task shard coordinates")
	}
	return task.ShardIndex, task.ShardTotal, nil
}
