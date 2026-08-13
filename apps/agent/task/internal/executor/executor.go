package executor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
	"time"

	"vogo-task-agent/internal/protocol"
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
	handlers map[string]Handler
}

type RegistryOptions struct {
	Enabled         []string
	AllowedCommands []string
	WorkspaceRoot   string
	MaxOutputBytes  int
	KillGrace       time.Duration
	HTTP            HTTPOptions
}

func NewEmptyRegistry() *Registry {
	return &Registry{handlers: make(map[string]Handler)}
}

func NewRegistry(options RegistryOptions) (*Registry, error) {
	if options.MaxOutputBytes <= 0 {
		options.MaxOutputBytes = 256 * 1024
	}
	if options.KillGrace <= 0 {
		options.KillGrace = 2 * time.Second
	}
	commandOptions := CommandOptions{
		AllowedCommands: options.AllowedCommands,
		WorkspaceRoot:   options.WorkspaceRoot,
		MaxOutputBytes:  options.MaxOutputBytes,
		KillGrace:       options.KillGrace,
	}
	httpHandler, err := NewHTTPHandler(options.HTTP)
	if err != nil {
		return nil, err
	}
	available := map[string]Handler{
		"command":    NewCommandHandler(commandOptions),
		"shell":      NewScriptHandler("shell", commandOptions),
		"python":     NewScriptHandler("python", commandOptions),
		"nodejs":     NewScriptHandler("nodejs", commandOptions),
		"php":        NewScriptHandler("php", commandOptions),
		"powershell": NewScriptHandler("powershell", commandOptions),
		"http":       httpHandler,
	}
	registry := NewEmptyRegistry()
	for _, name := range options.Enabled {
		name = strings.ToLower(strings.TrimSpace(name))
		handler, ok := available[name]
		if !ok {
			return nil, fmt.Errorf("unsupported handler %q", name)
		}
		if process, ok := handler.(*processHandler); ok && process.workspaceErr != nil {
			return nil, fmt.Errorf("prepare handler workspace: %w", process.workspaceErr)
		}
		if process, ok := handler.(*processHandler); ok {
			if err := process.validateRuntime(); err != nil {
				return nil, err
			}
		}
		registry.Register(name, handler)
	}
	if len(registry.handlers) == 0 {
		return nil, errors.New("no handlers enabled")
	}
	return registry, nil
}

func (r *Registry) Register(name string, handler Handler) {
	if r == nil || handler == nil {
		return
	}
	r.handlers[strings.ToLower(strings.TrimSpace(name))] = handler
}

func (r *Registry) Get(name string) (Handler, bool) {
	if r == nil {
		return nil, false
	}
	handler, ok := r.handlers[strings.ToLower(strings.TrimSpace(name))]
	return handler, ok
}

func (r *Registry) Capabilities() []string {
	items := make([]string, 0, len(r.handlers))
	for name := range r.handlers {
		items = append(items, name)
	}
	sort.Strings(items)
	return items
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
