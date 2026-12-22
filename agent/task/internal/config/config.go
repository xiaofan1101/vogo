package config

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	clientconfig "vogo-agent-client/config"
	"vogo-agent-client/identity"
	"vogo-task-agent/internal/protocol"
)

// AgentType 是 Task Agent 的类型，用在请求头、证书身份、数据目录和程序文件名里。
const AgentType = "task"

// DefaultPythonInterpreter 是没有配置 scripts.python.interpreter 时用的 Python 解释器。只用绝对路径，不按 PATH 查找。
const DefaultPythonInterpreter = "/usr/bin/python3"

type Config struct {
	Server   clientconfig.ServerConfig `json:"server" yaml:"server"`
	Agent    AgentConfig               `json:"agent" yaml:"agent"`
	Handlers HandlerConfig             `json:"handlers" yaml:"handlers"`
	Scripts  ScriptsConfig             `json:"scripts" yaml:"scripts"`
	HTTP     HTTPConfig                `json:"http" yaml:"http"`
	Runtime  RuntimeConfig             `json:"runtime" yaml:"runtime"`
	Logger   clientconfig.LoggerConfig `json:"logger" yaml:"logger"`
	Paths    Paths                     `json:"-" yaml:"-"`
}

// Paths 是数据目录下各项的位置，由数据目录算出，不能配置。各种 Agent 都有的几项见 clientconfig.Paths，其余是 Task Agent 自己的：
//
//	<数据目录>/task/spool/               日志的本地缓冲
//	<数据目录>/task/completions/         完成记录的本地缓冲
//	<数据目录>/task/workspace/<尝试编号>/ 每次执行一个目录，跑完删除
//	<数据目录>/task/state/<类型>/<脚本名>/ 需要跨次保留数据的脚本自己管理
type Paths struct {
	clientconfig.Paths
	Spool       string
	Completions string
	Workspace   string
	State       string
}

// NewPaths 按数据目录算出各项位置。
func NewPaths(root string) Paths {
	common := clientconfig.NewPaths(root, AgentType)
	return Paths{
		Paths:       common,
		Spool:       filepath.Join(common.AgentDir, "spool"),
		Completions: filepath.Join(common.AgentDir, "completions"),
		Workspace:   filepath.Join(common.AgentDir, "workspace"),
		State:       filepath.Join(common.AgentDir, "state"),
	}
}

type AgentConfig struct {
	TenantID           string            `json:"-" yaml:"-"`
	MachineID          string            `json:"machineId" yaml:"machineId,omitempty"`
	ID                 string            `json:"id" yaml:"id,omitempty"`
	Environment        string            `json:"-" yaml:"-"`
	Labels             map[string]string `json:"labels" yaml:"labels"`
	Slots              int               `json:"slots" yaml:"slots"`
	HeartbeatInterval  time.Duration     `json:"heartbeatInterval" yaml:"heartbeatInterval"`
	PollTimeout        time.Duration     `json:"pollTimeout" yaml:"pollTimeout"`
	LeaseRenewInterval time.Duration     `json:"leaseRenewInterval" yaml:"leaseRenewInterval"`
	ShutdownTimeout    time.Duration     `json:"shutdownTimeout" yaml:"shutdownTimeout"`
	LogChunkBytes      int               `json:"logChunkBytes" yaml:"logChunkBytes"`
	SpoolMaxBytes      int64             `json:"spoolMaxBytes" yaml:"spoolMaxBytes"`
	CompletionMaxBytes int64             `json:"completionMaxBytes" yaml:"completionMaxBytes"`
	DeadLetterMaxBytes int64             `json:"deadLetterMaxBytes" yaml:"deadLetterMaxBytes"`
	Capabilities       []string          `json:"capabilities" yaml:"capabilities"`
}

// HandlerConfig 是任务类型（http、python、go）的开关和输出上限。
type HandlerConfig struct {
	Enabled        []string      `json:"enabled" yaml:"enabled"`
	MaxOutputBytes int           `json:"maxOutputBytes" yaml:"maxOutputBytes"`
	KillGrace      time.Duration `json:"killGrace" yaml:"killGrace"`
}

// ScriptsConfig 是内置脚本的本地设置。Enabled 为空表示程序里的内置脚本全部可用；不为空时只有其中的可用，
// 写法是「类型/名称」，例如 python/example_echo。Server 不能放宽这里的范围。
type ScriptsConfig struct {
	Enabled []string     `json:"enabled" yaml:"enabled"`
	Python  PythonConfig `json:"python" yaml:"python"`
}

// PythonConfig 是 Python 脚本的解释器，必须是绝对路径。
type PythonConfig struct {
	Interpreter string `json:"interpreter" yaml:"interpreter"`
}

type HTTPConfig struct {
	Timeout          time.Duration `json:"timeout" yaml:"timeout"`
	MaxResponseBytes int64         `json:"maxResponseBytes" yaml:"maxResponseBytes"`
	AllowedCIDRs     []string      `json:"allowedCidrs" yaml:"allowedCidrs"`
}

type RuntimeConfig struct {
	MaxExecutionSeconds int `json:"maxExecutionSeconds" yaml:"maxExecutionSeconds"`
	MaxPayloadBytes     int `json:"maxPayloadBytes" yaml:"maxPayloadBytes"`
}

func Default() Config {
	return Config{
		Server: clientconfig.DefaultServer(),
		Agent: AgentConfig{
			TenantID:           "default",
			MachineID:          "machine-local",
			Environment:        "default",
			Slots:              1,
			HeartbeatInterval:  10 * time.Second,
			PollTimeout:        25 * time.Second,
			LeaseRenewInterval: 5 * time.Second,
			ShutdownTimeout:    30 * time.Second,
			LogChunkBytes:      32 * 1024,
			SpoolMaxBytes:      64 * 1024 * 1024,
			CompletionMaxBytes: 64 * 1024 * 1024,
			DeadLetterMaxBytes: 64 * 1024 * 1024,
		},
		Handlers: HandlerConfig{
			Enabled:        []string{"http", "python", "go"},
			MaxOutputBytes: 256 * 1024,
			KillGrace:      2 * time.Second,
		},
		Scripts: ScriptsConfig{Python: PythonConfig{Interpreter: DefaultPythonInterpreter}},
		HTTP:    HTTPConfig{Timeout: 30 * time.Second, MaxResponseBytes: 1024 * 1024},
		Runtime: RuntimeConfig{MaxExecutionSeconds: 24 * 60 * 60, MaxPayloadBytes: 4 * 1024 * 1024},
		Logger:  clientconfig.DefaultLogger(),
	}
}

// Load reads the immutable base configuration and Server trust root from
// GoFrame resources, then overlays the tenant bootstrap data appended to the
// executable. No external Agent configuration file is consulted.
func Load(ctx context.Context, executablePath string) (Config, error) {
	embedded, err := clientconfig.ReadEmbedded(executablePath)
	if err != nil {
		return Config{}, err
	}
	return LoadContent(ctx, embedded)
}

// LoadContent is the deterministic configuration assembly boundary used by
// Load and tests. Values which identify a tenant installation are accepted
// only from the Server-generated download footer, never from the base resource.
func LoadContent(ctx context.Context, embedded clientconfig.Embedded) (Config, error) {
	cfg := Default()
	// Packaged deployments must not inherit development identities. When the
	// embedded base omits them, stable IDs are generated into local data files.
	cfg.Agent.MachineID = ""
	cfg.Agent.ID = ""
	adapter, err := embedded.DecodeBase(ctx, &cfg)
	if err != nil {
		return Config{}, err
	}
	cfg.Agent.TenantID = embedded.Bootstrap.TenantID
	cfg.Agent.Environment = embedded.Bootstrap.Environment
	cfg.Server.EnrollmentToken = embedded.Bootstrap.EnrollmentToken
	cfg.Server.TLS.CAPEM = append([]byte(nil), embedded.ServerCA...)
	cfg.applyPaths(NewPaths(embedded.DataRoot))
	if strings.TrimSpace(cfg.Scripts.Python.Interpreter) == "" {
		cfg.Scripts.Python.Interpreter = DefaultPythonInterpreter
	}
	resolved, err := cfg.Paths.ResolveIdentity(cfg.Identity())
	if err != nil {
		return Config{}, err
	}
	cfg.Agent.MachineID, cfg.Agent.ID = resolved.MachineID, resolved.ID
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	if err := clientconfig.ConfigureGoFrame(adapter, cfg.Logger); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Identity 是这个 Agent 实例的完整身份。
func (c Config) Identity() identity.Agent {
	return identity.Agent{
		TenantID: c.Agent.TenantID, Environment: c.Agent.Environment, MachineID: c.Agent.MachineID,
		Type: AgentType, ID: c.Agent.ID,
	}
}

func (c Config) Validate() error {
	if err := c.Server.Validate(); err != nil {
		return err
	}
	if err := c.Identity().Validate(); err != nil {
		return err
	}
	if err := protocol.ValidateRegistrationMetadata(c.Agent.Labels, c.Agent.Capabilities); err != nil {
		return err
	}
	if !filepath.IsAbs(c.Paths.AgentDir) {
		return errors.New("the Agent data directory must be an absolute path")
	}
	if c.Agent.Slots <= 0 || c.Agent.Slots > protocol.MaxAgentSlots {
		return errors.New("agent.slots must be between 1 and 1000")
	}
	if c.Agent.HeartbeatInterval <= 0 || c.Agent.PollTimeout <= 0 || c.Agent.LeaseRenewInterval <= 0 || c.Agent.ShutdownTimeout <= 0 {
		return errors.New("agent timing values must be positive")
	}
	if c.Agent.LeaseRenewInterval >= c.Agent.HeartbeatInterval {
		return errors.New("agent.leaseRenewInterval must be shorter than heartbeatInterval")
	}
	if c.Agent.LogChunkBytes < utf8.UTFMax || c.Agent.LogChunkBytes > protocol.MaxLogChunkBytes || c.Agent.SpoolMaxBytes <= int64(c.Agent.LogChunkBytes) {
		return errors.New("agent log chunk must be 4..65536 bytes and the spool must be larger")
	}
	if c.Agent.CompletionMaxBytes <= 0 || c.Agent.DeadLetterMaxBytes <= 0 {
		return errors.New("agent completion and dead-letter capacities must be positive")
	}
	if len(c.Handlers.Enabled) == 0 || c.Handlers.MaxOutputBytes <= 0 ||
		c.Handlers.MaxOutputBytes > protocol.MaxProcessOutputBytes || c.Handlers.KillGrace <= 0 {
		return errors.New("at least one handler and positive handler limits are required")
	}
	enabledHandlers := make(map[string]struct{}, len(c.Handlers.Enabled))
	for _, handlerType := range c.Handlers.Enabled {
		enabledHandlers[strings.ToLower(strings.TrimSpace(handlerType))] = struct{}{}
	}
	if _, pythonEnabled := enabledHandlers["python"]; pythonEnabled && !filepath.IsAbs(strings.TrimSpace(c.Scripts.Python.Interpreter)) {
		return errors.New("scripts.python.interpreter must be an absolute path when the python handler is enabled")
	}
	for _, capability := range c.Agent.Capabilities {
		if _, enabled := enabledHandlers[strings.ToLower(strings.TrimSpace(capability))]; !enabled {
			return errors.New("agent.capabilities must be a subset of handlers.enabled")
		}
	}
	if c.HTTP.Timeout <= 0 || c.HTTP.MaxResponseBytes <= 0 || c.HTTP.MaxResponseBytes > protocol.MaxHTTPResponseBytes {
		return errors.New("HTTP handler limits must be positive and fit the completion protocol")
	}
	if c.Runtime.MaxExecutionSeconds <= 0 || c.Runtime.MaxExecutionSeconds > 24*60*60 ||
		c.Runtime.MaxPayloadBytes <= 0 || int64(c.Runtime.MaxPayloadBytes) > c.Server.MaxMessageBytes {
		return errors.New("runtime execution and payload limits must be positive and not exceed packaged safety bounds")
	}
	return c.Logger.Validate()
}

// applyPaths 把固定位置填进各项配置。
func (c *Config) applyPaths(paths Paths) {
	c.Paths = paths
	c.Server = c.Server.WithCredentialsIn(paths.Credentials)
	c.Logger.Path = paths.Logs
}
