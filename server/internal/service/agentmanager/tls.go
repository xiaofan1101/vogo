package agentmanager

import (
	"crypto/tls"

	"github.com/gogf/gf/v2/errors/gerror"
)

func loadMutualTLSConfig(config Config) (*tls.Config, error) {
	certificate, err := tls.LoadX509KeyPair(config.CertFile, config.KeyFile)
	if err != nil {
		return nil, gerror.Wrap(err, "加载 Agent Manager 服务端证书失败")
	}
	return &tls.Config{
		Certificates: []tls.Certificate{certificate},
		// Tenant/environment CA roots are stored in the database. The TLS layer
		// requests a client certificate so the enrollment endpoint can bootstrap
		// without one. Every WebSocket upgrade separately requires proof of the
		// client key and verifies the chain against the authenticated environment
		// CA before any protocol message is handled.
		ClientAuth: tls.RequestClientCert,
		MinVersion: tls.VersionTLS13,
		NextProtos: []string{"http/1.1"},
	}, nil
}
