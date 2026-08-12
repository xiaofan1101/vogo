package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"vogo-agent/internal/protocol"

	"gopkg.in/yaml.v3"
)

const bearerTokenEnv = "VOGO_AGENT_BEARER_TOKEN"

type Config struct {
	Server   ServerConfig  `yaml:"server"`
	Agent    AgentConfig   `yaml:"agent"`
	Handlers HandlerConfig `yaml:"handlers"`
	HTTP     HTTPConfig    `yaml:"http"`
}

type ServerConfig struct {
	URL             string        `yaml:"url"`
	BearerToken     string        `yaml:"bearerToken"`
	BearerTokenFile string        `yaml:"bearerTokenFile"`
	RequestTimeout  time.Duration `yaml:"requestTimeout"`
	TLS             TLSConfig     `yaml:"tls"`
}

type TLSConfig struct {
	CAFile             string `yaml:"caFile"`
	CertFile           string `yaml:"certFile"`
	KeyFile            string `yaml:"keyFile"`
	ServerName         string `yaml:"serverName"`
	InsecureSkipVerify bool   `yaml:"insecureSkipVerify"`
}

type AgentConfig struct {
	ID                 string            `yaml:"id"`
	ExecutorGroup      string            `yaml:"executorGroup"`
	Labels             map[string]string `yaml:"labels"`
	Slots              int               `yaml:"slots"`
	DataDir            string            `yaml:"dataDir"`
	HeartbeatInterval  time.Duration     `yaml:"heartbeatInterval"`
	LongPollTimeout    time.Duration     `yaml:"longPollTimeout"`
	LeaseRenewInterval time.Duration     `yaml:"leaseRenewInterval"`
	ShutdownTimeout    time.Duration     `yaml:"shutdownTimeout"`
	LogChunkBytes      int               `yaml:"logChunkBytes"`
	SpoolMaxBytes      int64             `yaml:"spoolMaxBytes"`
	CompletionMaxBytes int64             `yaml:"completionMaxBytes"`
	DeadLetterMaxBytes int64             `yaml:"deadLetterMaxBytes"`
	Capabilities       []string          `yaml:"capabilities"`
}

type HandlerConfig struct {
	Enabled         []string      `yaml:"enabled"`
	AllowedCommands []string      `yaml:"allowedCommands"`
	WorkspaceRoot   string        `yaml:"workspaceRoot"`
	MaxOutputBytes  int           `yaml:"maxOutputBytes"`
	KillGrace       time.Duration `yaml:"killGrace"`
}

type HTTPConfig struct {
	Timeout          time.Duration `yaml:"timeout"`
	MaxResponseBytes int64         `yaml:"maxResponseBytes"`
	AllowedCIDRs     []string      `yaml:"allowedCidrs"`
}

func Default() Config {
	return Config{
		Server: ServerConfig{RequestTimeout: 35 * time.Second},
		Agent: AgentConfig{
			ExecutorGroup:      "default",
			Slots:              1,
			DataDir:            "./data",
			HeartbeatInterval:  10 * time.Second,
			LongPollTimeout:    25 * time.Second,
			LeaseRenewInterval: 5 * time.Second,
			ShutdownTimeout:    30 * time.Second,
			LogChunkBytes:      32 * 1024,
			SpoolMaxBytes:      64 * 1024 * 1024,
			CompletionMaxBytes: 64 * 1024 * 1024,
			DeadLetterMaxBytes: 64 * 1024 * 1024,
		},
		Handlers: HandlerConfig{
			Enabled:        []string{"shell", "python", "nodejs", "php", "http"},
			MaxOutputBytes: 256 * 1024,
			KillGrace:      2 * time.Second,
		},
		HTTP: HTTPConfig{Timeout: 30 * time.Second, MaxResponseBytes: 1024 * 1024},
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	file, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open agent config: %w", err)
	}
	defer file.Close()
	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode agent config: %w", err)
	}
	if token := strings.TrimSpace(os.Getenv(bearerTokenEnv)); token != "" {
		cfg.Server.BearerToken = token
		cfg.Server.BearerTokenFile = ""
	}
	if strings.TrimSpace(cfg.Handlers.WorkspaceRoot) == "" {
		cfg.Handlers.WorkspaceRoot = filepath.Join(cfg.Agent.DataDir, "workspace")
	}
	resolveRelativePaths(filepath.Dir(path), &cfg)
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	parsed, err := url.Parse(strings.TrimSpace(c.Server.URL))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return errors.New("server.url must be an absolute HTTP(S) URL")
	}
	if parsed.Scheme == "http" && !isLoopbackHost(parsed.Hostname()) {
		return errors.New("server.url must use HTTPS outside local development")
	}
	if strings.TrimSpace(c.Server.BearerToken) == "" && strings.TrimSpace(c.Server.BearerTokenFile) == "" {
		return errors.New("server bearer token or bearerTokenFile is required")
	}
	if (c.Server.TLS.CertFile == "") != (c.Server.TLS.KeyFile == "") {
		return errors.New("tls.certFile and tls.keyFile must be configured together")
	}
	if strings.TrimSpace(c.Agent.ID) == "" || strings.TrimSpace(c.Agent.ExecutorGroup) == "" {
		return errors.New("agent.id and agent.executorGroup are required")
	}
	if err := protocol.ValidateRegistrationMetadata(c.Agent.Labels, c.Agent.Capabilities); err != nil {
		return err
	}
	if strings.TrimSpace(c.Agent.DataDir) == "" {
		return errors.New("agent.dataDir is required")
	}
	if c.Agent.Slots <= 0 || c.Agent.Slots > protocol.MaxAgentSlots {
		return errors.New("agent.slots must be between 1 and 1000")
	}
	if c.Agent.HeartbeatInterval <= 0 || c.Agent.LongPollTimeout <= 0 || c.Agent.LeaseRenewInterval <= 0 || c.Agent.ShutdownTimeout <= 0 {
		return errors.New("agent timing values must be positive")
	}
	if c.Agent.LeaseRenewInterval >= c.Agent.HeartbeatInterval {
		return errors.New("agent.leaseRenewInterval must be shorter than heartbeatInterval")
	}
	if c.Server.RequestTimeout <= c.Agent.LongPollTimeout {
		return errors.New("server.requestTimeout must exceed agent.longPollTimeout")
	}
	if c.Agent.LogChunkBytes <= 0 || c.Agent.LogChunkBytes > protocol.MaxLogChunkBytes || c.Agent.SpoolMaxBytes <= int64(c.Agent.LogChunkBytes) {
		return errors.New("agent log chunk must be 1..65536 bytes and the spool must be larger")
	}
	if c.Agent.CompletionMaxBytes <= 0 || c.Agent.DeadLetterMaxBytes <= 0 {
		return errors.New("agent completion and dead-letter capacities must be positive")
	}
	if len(c.Handlers.Enabled) == 0 || c.Handlers.MaxOutputBytes <= 0 || c.Handlers.KillGrace <= 0 {
		return errors.New("at least one handler and positive handler limits are required")
	}
	enabledHandlers := make(map[string]struct{}, len(c.Handlers.Enabled))
	for _, handlerType := range c.Handlers.Enabled {
		enabledHandlers[strings.ToLower(strings.TrimSpace(handlerType))] = struct{}{}
	}
	if _, commandEnabled := enabledHandlers["command"]; commandEnabled {
		allowed := false
		for _, command := range c.Handlers.AllowedCommands {
			if strings.TrimSpace(command) != "" {
				allowed = true
				break
			}
		}
		if !allowed {
			return errors.New("handlers.allowedCommands is required when command handler is enabled")
		}
	}
	for _, capability := range c.Agent.Capabilities {
		if _, enabled := enabledHandlers[strings.ToLower(strings.TrimSpace(capability))]; !enabled {
			return errors.New("agent.capabilities must be a subset of handlers.enabled")
		}
	}
	if c.HTTP.Timeout <= 0 || c.HTTP.MaxResponseBytes <= 0 {
		return errors.New("HTTP handler limits must be positive")
	}
	return nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(strings.TrimSpace(host), "localhost") {
		return true
	}
	ip := net.ParseIP(strings.TrimSpace(host))
	return ip != nil && ip.IsLoopback()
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

func resolveRelativePaths(base string, cfg *Config) {
	for _, item := range []*string{
		&cfg.Server.BearerTokenFile,
		&cfg.Server.TLS.CAFile,
		&cfg.Server.TLS.CertFile,
		&cfg.Server.TLS.KeyFile,
		&cfg.Agent.DataDir,
		&cfg.Handlers.WorkspaceRoot,
	} {
		value := strings.TrimSpace(*item)
		if value != "" && !filepath.IsAbs(value) {
			*item = filepath.Clean(filepath.Join(base, value))
		}
	}
}

// EffectiveWorkspaceRoot returns the configured workspace or its data-directory default.
// Load materializes this default, while this method also supports programmatic Config values.
func (c Config) EffectiveWorkspaceRoot() string {
	if root := strings.TrimSpace(c.Handlers.WorkspaceRoot); root != "" {
		return root
	}
	return filepath.Join(c.Agent.DataDir, "workspace")
}
