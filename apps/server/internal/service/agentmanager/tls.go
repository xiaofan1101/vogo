package agentmanager

import (
	"crypto/tls"
	"crypto/x509"
	"os"

	"github.com/gogf/gf/v2/errors/gerror"
)

func loadMutualTLSConfig(config Config) (*tls.Config, error) {
	certificate, err := tls.LoadX509KeyPair(config.CertFile, config.KeyFile)
	if err != nil {
		return nil, gerror.Wrap(err, "加载 Agent Manager 服务端证书失败")
	}
	clientCAPEM, err := os.ReadFile(config.ClientCAFile)
	if err != nil {
		return nil, gerror.Wrap(err, "读取 Agent Manager 客户端 CA 失败")
	}
	clientCAs := x509.NewCertPool()
	if !clientCAs.AppendCertsFromPEM(clientCAPEM) {
		return nil, gerror.New("Agent Manager 客户端 CA 文件不包含有效证书")
	}
	return &tls.Config{
		Certificates: []tls.Certificate{certificate},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    clientCAs,
		MinVersion:   tls.VersionTLS13,
		NextProtos:   []string{"http/1.1"},
	}, nil
}
