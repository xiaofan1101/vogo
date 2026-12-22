package config

import (
	"bytes"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// packedResourceFile 是 gf pack 生成的资源文件在 Agent 模块里的位置，由 scripts/vogo/vogo.sh 用 overlay 映射进构建。
const packedResourceFile = "internal/packed/zz_build_pack_data.go"

// reservedLabelWords 出现在标签名里说明标签可能带凭据或租户资料；发布包的标签会公开给所有下载者。
var reservedLabelWords = []string{
	"password", "passwd", "token", "secret", "privatekey", "accesskey", "apikey", "credential", "authorization", "tenantid",
}

// PrepareTemplate 只将可共享字段重新编码进发布包。target 指向已填好默认值的配置结构，valid 在写入后检查它。
// 解析错误可能包含原文，不能交给构建日志。
func PrepareTemplate(base, serverCA []byte, target any, valid func(root []byte) bool) ([]byte, []byte, error) {
	root, ok := publicRoot(serverCA)
	if !ok {
		return nil, nil, errors.New("expected one currently valid public Server root CA certificate for the Agent")
	}
	decoder := yaml.NewDecoder(bytes.NewReader(base))
	decoder.KnownFields(true)
	if decoder.Decode(target) != nil || decoder.Decode(new(any)) != io.EOF || !valid(root) {
		return nil, nil, errors.New("invalid shared Agent template: use only public settings from config.example.yaml")
	}
	data, err := yaml.Marshal(target)
	if err != nil {
		return nil, nil, errors.New("cannot encode shared Agent template")
	}
	return data, root, nil
}

// StageTemplate 是各种 Agent 的 cmd/prepare-template 的主体。arguments 依次是基础配置、Server 根证书和临时目录；
// 检查通过后把 gf pack 只需要的两份公开内容写进临时目录。报错不含输入的原文和路径。
func StageTemplate(arguments []string, prepare func(base, serverCA []byte) ([]byte, []byte, error)) error {
	if len(arguments) != 3 {
		return errors.New("expected base config, public CA and staging directory")
	}
	base, err := os.ReadFile(arguments[0])
	if err != nil {
		return errors.New("cannot read Agent base configuration")
	}
	ca, err := os.ReadFile(arguments[1])
	if err != nil {
		return errors.New("cannot read Server root CA")
	}
	shared, root, err := prepare(base, ca)
	if err != nil {
		return err
	}
	stage, err := filepath.Abs(arguments[2])
	if err != nil {
		return errors.New("cannot resolve staging directory")
	}
	// go -C 在 Agent 模块根下解析映射。测试和各平台编译只使用同一份临时生成文件。
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {
		packedResourceFile: filepath.Join(stage, filepath.Base(packedResourceFile)),
	}})
	if err != nil {
		return errors.New("cannot prepare Agent build overlay")
	}
	for path, data := range map[string][]byte{baseConfigResource: shared, serverCAResource: root, "overlay.json": overlay} {
		target := filepath.Join(stage, path)
		if os.MkdirAll(filepath.Dir(target), 0o700) != nil || os.WriteFile(target, data, 0o600) != nil {
			return errors.New("cannot stage shared Agent resources")
		}
	}
	return nil
}

// IsShareable 判断网关地址能不能写进公开的发布包：不带用户信息、查询参数或片段。
func (c ServerConfig) IsShareable() bool {
	address, err := url.Parse(c.URL)
	return err == nil && address.Hostname() != "" && address.User == nil && address.RawQuery == "" &&
		!address.ForceQuery && address.Fragment == ""
}

// AreLabelsShareable 判断标签能不能写进公开的发布包。
func AreLabelsShareable(labels map[string]string) bool {
	for key, value := range labels {
		name := strings.ToLower(strings.NewReplacer("-", "", "_", "", ".", "").Replace(key))
		for _, reserved := range reservedLabelWords {
			if strings.Contains(name, reserved) {
				return false
			}
		}
		if strings.ContainsAny(key+value, "\r\n") {
			return false
		}
	}
	return true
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
