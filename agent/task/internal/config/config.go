package config

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	agentbundle "vogo-agent-bundle"
	clientidentity "vogo-agent-client/identity"
	"vogo-task-agent/internal/protocol"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
	"github.com/gogf/gf/v2/os/gres"
	"github.com/gogf/gf/v2/util/gconv"
)

const (
	baseConfigResource = "manifest/config/config.yaml"
	serverCAResource   = "resource/certs/server-ca.crt"
)

// 数据目录固定，不能配置（与 Server 的数据目录同一做法）：发布构建是 /data/vogo/agent（Windows 是
// C:\ProgramData\vogo\agent），开发和测试构建是运行目录下的 vogo/agent。发布构建由 scripts/vogo/vogo.sh 用
// -ldflags "-X vogo-task-agent/internal/config.buildMode=release" 标记。
const (
	releaseBuildMode   = "release"
	productRoot        = "/data/vogo/agent"
	windowsProductRoot = `C:\ProgramData\vogo\agent`
	developRoot        = "vogo/agent"
)

// DefaultPythonInterpreter 是没有配置 scripts.python.interpreter 时用的 Python 解释器。只用绝对路径，不按 PATH 查找。
const DefaultPythonInterpreter = "/usr/bin/python3"

var buildMode string

// DataRoot 返回这个构建的数据目录（绝对路径）。
func DataRoot() (string, error) {
	if buildMode == releaseBuildMode {
		if runtime.GOOS == "windows" {
			return windowsProductRoot, nil
		}
		return productRoot, nil
	}
	root, err := filepath.Abs(developRoot)
	if err != nil {
		return "", gerror.Wrap(err, "resolve development Agent data directory")
	}
	return root, nil
}

type Config struct {
	Server   ServerConfig  `json:"server" yaml:"server"`
	Agent    AgentConfig   `json:"agent" yaml:"agent"`
	Handlers HandlerConfig `json:"handlers" yaml:"handlers"`
	Scripts  ScriptsConfig `json:"scripts" yaml:"scripts"`
	HTTP     HTTPConfig    `json:"http" yaml:"http"`
	Runtime  RuntimeConfig `json:"runtime" yaml:"runtime"`
	Logger   LoggerConfig  `json:"logger" yaml:"logger"`
	Paths    Paths         `json:"-" yaml:"-"`
}

// Paths 是数据目录下各项的位置，由数据目录算出，不能配置：
//
//	<数据目录>/machine-id                同一台机器上各种 Agent 共用
//	<数据目录>/task/agent-id
//	<数据目录>/task/credentials/         客户端证书、私钥、令牌
//	<数据目录>/task/logs/
//	<数据目录>/task/spool/               日志的本地缓冲
//	<数据目录>/task/completions/         完成记录的本地缓冲
//	<数据目录>/task/workspace/<尝试编号>/ 每次执行一个目录，跑完删除
//	<数据目录>/task/state/<类型>/<脚本名>/ 需要跨次保留数据的脚本自己管理
type Paths struct {
	Root          string
	MachineIDFile string
	TaskDir       string
	AgentIDFile   string
	Credentials   string
	Logs          string
	Spool         string
	Completions   string
	Workspace     string
	State         string
}

// NewPaths 按数据目录算出各项位置。
func NewPaths(root string) Paths {
	task := filepath.Join(root, "task")
	return Paths{
		Root:          root,
		MachineIDFile: filepath.Join(root, "machine-id"),
		TaskDir:       task,
		AgentIDFile:   filepath.Join(task, "agent-id"),
		Credentials:   filepath.Join(task, "credentials"),
		Logs:          filepath.Join(task, "logs"),
		Spool:         filepath.Join(task, "spool"),
		Completions:   filepath.Join(task, "completions"),
		Workspace:     filepath.Join(task, "workspace"),
		State:         filepath.Join(task, "state"),
	}
}

type ServerConfig struct {
	URL             string        `json:"url" yaml:"url"`
	BearerToken     string        `json:"-" yaml:"-"`
	BearerTokenFile string        `json:"-" yaml:"-"`
	EnrollmentToken string        `json:"-" yaml:"-"`
	ReconnectMin    time.Duration `json:"reconnectMin" yaml:"reconnectMin"`
	ReconnectMax    time.Duration `json:"reconnectMax" yaml:"reconnectMax"`
	PingInterval    time.Duration `json:"pingInterval" yaml:"pingInterval"`
	PongTimeout     time.Duration `json:"pongTimeout" yaml:"pongTimeout"`
	WriteTimeout    time.Duration `json:"writeTimeout" yaml:"writeTimeout"`
	MaxMessageBytes int64         `json:"maxMessageBytes" yaml:"maxMessageBytes"`
	TLS             TLSConfig     `json:"tls" yaml:"tls"`
}

type TLSConfig struct {
	CAPEM      []byte `json:"-" yaml:"-"`
	CertFile   string `json:"-" yaml:"-"`
	KeyFile    string `json:"-" yaml:"-"`
	ServerName string `json:"serverName" yaml:"serverName"`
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

type LoggerConfig struct {
	// GoFrame reads these two options directly from the shared resource.
	Level                string        `json:"level" yaml:"level,omitempty"`
	Stdout               *bool         `json:"stdout" yaml:"stdout,omitempty"`
	Path                 string        `json:"-" yaml:"-"`
	RotateSize           int64         `json:"rotateSize" yaml:"rotateSize"`
	RotateBackupLimit    int           `json:"rotateBackupLimit" yaml:"rotateBackupLimit"`
	RotateBackupExpire   time.Duration `json:"rotateBackupExpire" yaml:"rotateBackupExpire"`
	RotateBackupCompress int           `json:"rotateBackupCompress" yaml:"rotateBackupCompress"`
}

func Default() Config {
	return Config{
		Server: ServerConfig{
			ReconnectMin: 100 * time.Millisecond, ReconnectMax: 5 * time.Second,
			PingInterval: 20 * time.Second, PongTimeout: 60 * time.Second,
			WriteTimeout: 10 * time.Second, MaxMessageBytes: 4 * 1024 * 1024,
		},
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
		Logger: LoggerConfig{
			RotateSize: 20 * 1024 * 1024, RotateBackupLimit: 10,
			RotateBackupExpire: 7 * 24 * time.Hour, RotateBackupCompress: 6,
		},
	}
}

// Load reads the immutable base configuration and Server trust root from
// GoFrame resources, then overlays the tenant bootstrap data appended to the
// executable. No external Agent configuration file is consulted.
func Load(ctx context.Context, executablePath string) (Config, error) {
	base := gres.GetContent(baseConfigResource)
	if len(base) == 0 {
		return Config{}, gerror.Newf("embedded Agent base configuration %q is missing", baseConfigResource)
	}
	serverCA := gres.GetContent(serverCAResource)
	if len(serverCA) == 0 {
		return Config{}, gerror.Newf("embedded Server CA %q is missing", serverCAResource)
	}
	file, err := os.Open(executablePath)
	if err != nil {
		return Config{}, gerror.Wrap(err, "open Agent executable")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return Config{}, gerror.Wrap(err, "stat Agent executable")
	}
	bootstrap, _, err := agentbundle.Read(file, info.Size())
	if err != nil {
		return Config{}, gerror.Wrap(err, "read Agent bootstrap footer")
	}
	root, err := DataRoot()
	if err != nil {
		return Config{}, err
	}
	return LoadContent(ctx, base, serverCA, bootstrap, root)
}

// forbiddenBaseKeys 是不能写进内置基础配置的项：租户、运行环境和票据只来自 Server 附加在程序末尾的信息，
// 数据目录下的各项位置固定（见 Paths）。
var forbiddenBaseKeys = []string{
	"agent.tenantId", "agent.environment", "server.bearerToken", "server.enrollmentToken", "server.enrollmentTokenFile",
	"server.tls.caFile", "server.bearerTokenFile", "server.tls.certFile", "server.tls.keyFile",
	"agent.machineIdFile", "agent.idFile", "agent.dataDir", "logger.path",
}

// LoadContent is the deterministic configuration assembly boundary used by
// Load and tests. Values which identify a tenant installation are accepted
// only from the Server-generated download footer, never from the base resource.
// dataRoot is the fixed data directory (see DataRoot); tests pass a temporary one.
func LoadContent(ctx context.Context, base, serverCA []byte, bootstrap agentbundle.BootstrapConfig, dataRoot string) (Config, error) {
	adapter, err := gcfg.NewAdapterContent(string(base))
	if err != nil {
		return Config{}, gerror.Wrap(err, "decode embedded Agent base configuration")
	}
	for _, path := range forbiddenBaseKeys {
		value, getErr := adapter.Get(ctx, path)
		if getErr != nil {
			return Config{}, gerror.Wrapf(getErr, "read forbidden static configuration %q", path)
		}
		if value != nil {
			return Config{}, gerror.Newf("%s must not be set in the embedded base configuration: it comes from the Agent bundle, the embedded trust resource or the fixed data directory", path)
		}
	}
	data, err := adapter.Data(ctx)
	if err != nil {
		return Config{}, gerror.Wrap(err, "read embedded Agent base configuration")
	}
	cfg := Default()
	// Packaged deployments must not inherit development identities. When the
	// embedded base omits them, stable IDs are generated into local data files.
	cfg.Agent.MachineID = ""
	cfg.Agent.ID = ""
	if err = gconv.Struct(data, &cfg); err != nil {
		return Config{}, gerror.Wrap(err, "map embedded Agent base configuration")
	}
	cfg.Agent.TenantID = bootstrap.TenantID
	cfg.Agent.Environment = bootstrap.Environment
	cfg.Server.EnrollmentToken = bootstrap.EnrollmentToken
	cfg.Server.TLS.CAPEM = append([]byte(nil), serverCA...)
	cfg.applyPaths(NewPaths(dataRoot))
	if strings.TrimSpace(cfg.Scripts.Python.Interpreter) == "" {
		cfg.Scripts.Python.Interpreter = DefaultPythonInterpreter
	}
	if err := resolveAgentIdentity(&cfg); err != nil {
		return Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	// Reuse the same immutable content adapter for GoFrame components such as
	// glog. The dynamic secret-bearing footer is deliberately not exposed via
	// the global configuration registry.
	g.Cfg().SetAdapter(adapter)
	loggerConfig := g.Log().GetConfig()
	loggerConfig.Path = cfg.Logger.Path
	loggerConfig.RotateSize = cfg.Logger.RotateSize
	loggerConfig.RotateBackupLimit = cfg.Logger.RotateBackupLimit
	loggerConfig.RotateBackupExpire = cfg.Logger.RotateBackupExpire
	loggerConfig.RotateBackupCompress = cfg.Logger.RotateBackupCompress
	if err = g.Log().SetConfig(loggerConfig); err != nil {
		return Config{}, gerror.Wrap(err, "configure embedded Agent log path")
	}
	return cfg, nil
}

func (c Config) Validate() error {
	parsed, err := url.Parse(strings.TrimSpace(c.Server.URL))
	if err != nil || parsed.Host == "" || parsed.Scheme != "wss" {
		return errors.New("server.url must be an absolute WSS URL")
	}
	if strings.TrimSpace(c.Server.BearerToken) != "" && strings.TrimSpace(c.Server.BearerTokenFile) != "" {
		return errors.New("configure only one of server.bearerToken or server.bearerTokenFile")
	}
	if !c.Server.AutomaticEnrollmentConfigured() {
		return errors.New("embedded Server CA and writable bearerTokenFile, certFile and keyFile paths are required")
	}
	if c.Server.ReconnectMin <= 0 || c.Server.ReconnectMax < c.Server.ReconnectMin || c.Server.PingInterval <= 0 ||
		c.Server.PongTimeout <= c.Server.PingInterval || c.Server.WriteTimeout <= 0 || c.Server.MaxMessageBytes <= 0 {
		return errors.New("server WebSocket timing, reconnect and message limits are invalid")
	}
	if strings.TrimSpace(c.Agent.TenantID) == "" {
		return errors.New("agent.tenantId is required")
	}
	if err := protocol.ValidateAgentID(c.Agent.MachineID); err != nil {
		return fmt.Errorf("invalid agent.machineId: %w", err)
	}
	if err := protocol.ValidateAgentID(c.Agent.ID); err != nil {
		return err
	}
	if strings.TrimSpace(c.Agent.Environment) == "" {
		return errors.New("agent.environment is required")
	}
	if err := protocol.ValidateRegistrationMetadata(c.Agent.Labels, c.Agent.Capabilities); err != nil {
		return err
	}
	if strings.TrimSpace(c.Paths.TaskDir) == "" || !filepath.IsAbs(c.Paths.TaskDir) {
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
	if strings.TrimSpace(c.Logger.Path) == "" || c.Logger.RotateSize <= 0 || c.Logger.RotateBackupLimit <= 0 ||
		c.Logger.RotateBackupExpire <= 0 || c.Logger.RotateBackupCompress < 0 || c.Logger.RotateBackupCompress > 9 {
		return errors.New("logger path and rolling log retention settings are invalid")
	}
	return nil
}

func (c Config) TokenProvider() func() (string, error) {
	inline := strings.TrimSpace(c.Server.BearerToken)
	path := strings.TrimSpace(c.Server.BearerTokenFile)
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

// applyPaths 把固定位置填进各项配置。
func (c *Config) applyPaths(paths Paths) {
	c.Paths = paths
	c.Server.BearerTokenFile = filepath.Join(paths.Credentials, "bearer-token")
	c.Server.TLS.CertFile = filepath.Join(paths.Credentials, "client.crt")
	c.Server.TLS.KeyFile = filepath.Join(paths.Credentials, "client.key")
	c.Logger.Path = paths.Logs
}

func (c ServerConfig) AutomaticEnrollmentConfigured() bool {
	return strings.TrimSpace(c.BearerTokenFile) != "" && len(c.TLS.CAPEM) != 0 &&
		strings.TrimSpace(c.TLS.CertFile) != "" && strings.TrimSpace(c.TLS.KeyFile) != ""
}

func resolveAgentIdentity(cfg *Config) error {
	if strings.TrimSpace(cfg.Agent.MachineID) == "" {
		value, err := clientidentity.LoadOrCreate(cfg.Paths.MachineIDFile, "machine")
		if err != nil {
			return fmt.Errorf("load machine identity: %w", err)
		}
		cfg.Agent.MachineID = value
	}
	if strings.TrimSpace(cfg.Agent.ID) == "" {
		value, err := clientidentity.LoadOrCreate(cfg.Paths.AgentIDFile, "task")
		if err != nil {
			return fmt.Errorf("load Task Agent identity: %w", err)
		}
		cfg.Agent.ID = value
	}
	return nil
}
