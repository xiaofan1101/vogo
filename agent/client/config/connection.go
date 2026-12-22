// Package config 是各种 Agent 共用的配置：网关连接、证书、日志、固定的数据目录，以及读取编进程序的基础配置和 Server
// 附加在程序末尾的租户信息。具体 Agent 在自己的配置结构里引用这里的类型，再加上自己的项。
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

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

func DefaultServer() ServerConfig {
	return ServerConfig{
		ReconnectMin: 100 * time.Millisecond, ReconnectMax: 5 * time.Second,
		PingInterval: 20 * time.Second, PongTimeout: 60 * time.Second,
		WriteTimeout: 10 * time.Second, MaxMessageBytes: 4 * 1024 * 1024,
	}
}

func DefaultLogger() LoggerConfig {
	return LoggerConfig{
		RotateSize: 20 * 1024 * 1024, RotateBackupLimit: 10,
		RotateBackupExpire: 7 * 24 * time.Hour, RotateBackupCompress: 6,
	}
}

func (c ServerConfig) Validate() error {
	parsed, err := url.Parse(strings.TrimSpace(c.URL))
	if err != nil || parsed.Host == "" || parsed.Scheme != "wss" {
		return errors.New("server.url must be an absolute WSS URL")
	}
	if strings.TrimSpace(c.BearerToken) != "" && strings.TrimSpace(c.BearerTokenFile) != "" {
		return errors.New("configure only one of server.bearerToken or server.bearerTokenFile")
	}
	if !c.AutomaticEnrollmentConfigured() {
		return errors.New("embedded Server CA and writable bearerTokenFile, certFile and keyFile paths are required")
	}
	if c.ReconnectMin <= 0 || c.ReconnectMax < c.ReconnectMin || c.PingInterval <= 0 ||
		c.PongTimeout <= c.PingInterval || c.WriteTimeout <= 0 || c.MaxMessageBytes <= 0 {
		return errors.New("server WebSocket timing, reconnect and message limits are invalid")
	}
	return nil
}

func (c LoggerConfig) Validate() error {
	if strings.TrimSpace(c.Path) == "" || c.RotateSize <= 0 || c.RotateBackupLimit <= 0 ||
		c.RotateBackupExpire <= 0 || c.RotateBackupCompress < 0 || c.RotateBackupCompress > 9 {
		return errors.New("logger path and rolling log retention settings are invalid")
	}
	return nil
}

func (c ServerConfig) AutomaticEnrollmentConfigured() bool {
	return strings.TrimSpace(c.BearerTokenFile) != "" && len(c.TLS.CAPEM) != 0 &&
		strings.TrimSpace(c.TLS.CertFile) != "" && strings.TrimSpace(c.TLS.KeyFile) != ""
}

// WithCredentialsIn 返回一份令牌、客户端证书和私钥都放在 directory 下的配置。
func (c ServerConfig) WithCredentialsIn(directory string) ServerConfig {
	c.BearerTokenFile = filepath.Join(directory, "bearer-token")
	c.TLS.CertFile = filepath.Join(directory, "client.crt")
	c.TLS.KeyFile = filepath.Join(directory, "client.key")
	return c
}

// TokenProvider 返回读取令牌的函数。令牌文件每次重新读，证书续期换发的新令牌不用重启就生效。
func (c ServerConfig) TokenProvider() func() (string, error) {
	inline := strings.TrimSpace(c.BearerToken)
	path := strings.TrimSpace(c.BearerTokenFile)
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
