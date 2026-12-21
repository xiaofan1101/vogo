package config

import (
	"bytes"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// PrepareTemplate 只将可共享字段重新编码进发布包。解析错误可能包含原文，不能交给构建日志。
func PrepareTemplate(base, serverCA []byte) ([]byte, []byte, error) {
	root, ok := publicRoot(serverCA)
	if !ok {
		return nil, nil, errors.New("expected one currently valid public Server root CA certificate for the Agent")
	}
	cfg := Default()
	cfg.Agent.MachineID = ""
	decoder := yaml.NewDecoder(bytes.NewReader(base))
	decoder.KnownFields(true)
	if decoder.Decode(&cfg) != nil || decoder.Decode(new(any)) != io.EOF || !cfg.validSharedTemplate(root) {
		return nil, nil, errors.New("invalid shared Agent template: use only public settings from config.example.yaml")
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, nil, errors.New("cannot encode shared Agent template")
	}
	return data, root, nil
}

func publicRoot(raw []byte) ([]byte, bool) {
	raw = bytes.TrimSpace(raw)
	// pem.Decode 会跳过第一个合法块之前的内容，故前缀、块数和尾部都要单独检查。
	if !bytes.HasPrefix(raw, []byte("-----BEGIN CERTIFICATE-----")) || bytes.Count(raw, []byte("-----BEGIN ")) != 1 {
		return nil, false
	}
	block, rest := pem.Decode(raw)
	if block == nil || block.Type != "CERTIFICATE" || len(block.Headers) != 0 || len(bytes.TrimSpace(rest)) != 0 {
		return nil, false
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	now := time.Now()
	if err != nil || !cert.IsCA || !cert.BasicConstraintsValid || !bytes.Equal(cert.RawIssuer, cert.RawSubject) ||
		now.Before(cert.NotBefore) || !now.Before(cert.NotAfter) || cert.CheckSignatureFrom(cert) != nil {
		return nil, false
	}
	return pem.EncodeToMemory(block), true
}

func (c Config) validSharedTemplate(root []byte) bool {
	address, err := url.Parse(c.Server.URL)
	if err != nil || address.Hostname() == "" || address.User != nil || address.RawQuery != "" || address.ForceQuery || address.Fragment != "" ||
		c.Agent.MachineID != "" || c.Agent.ID != "" {
		return false
	}
	for key, value := range c.Agent.Labels {
		name := strings.ToLower(strings.NewReplacer("-", "", "_", "", ".", "").Replace(key))
		for _, reserved := range []string{"password", "passwd", "token", "secret", "privatekey", "accesskey", "apikey", "credential", "authorization", "tenantid"} {
			if strings.Contains(name, reserved) {
				return false
			}
		}
		if strings.ContainsAny(key+value, "\r\n") {
			return false
		}
	}
	for _, cidr := range c.HTTP.AllowedCIDRs {
		if _, err := netip.ParsePrefix(cidr); err != nil {
			return false
		}
	}
	// 仅在校验副本中补齐下载时或首次启动时才有的字段。不能在构建机生成或读写安装身份。
	dir, err := filepath.Abs(".")
	if err != nil {
		return false
	}
	c.applyPaths(NewPaths(dir))
	c.Agent.MachineID, c.Agent.ID = "template", "template"
	c.Server.TLS.CAPEM = root
	return c.Validate() == nil
}
