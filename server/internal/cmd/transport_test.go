package cmd

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/contrib/drivers/pgsql/v2"
	_ "github.com/gogf/gf/contrib/nosql/redis/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/database/gredis"
	"github.com/gogf/gf/v2/frame/g"
)

// 用本地测试证书验证真实驱动会拒绝不可信的服务端，不连接项目数据库和 Redis。
func TestProductionDriversVerifyTLSPeers(t *testing.T) {
	server := httptest.NewUnstartedServer(nil)
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)
	root := filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(root, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("Redis rejects untrusted certificate", func(t *testing.T) {
		if err := loadReleaseFixture(t, strings.Replace(releaseFixture, "cache.example.org:6379", server.Listener.Addr().String(), 1)); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		config, err := gredis.ConfigFromMap(g.Cfg().MustGet(ctx, "redis.default").Map())
		if err != nil {
			t.Fatal("Redis 配置无效")
		}
		client, err := gredis.New(config)
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close(ctx)
		_, err = client.Do(ctx, "PING")
		var certErr *tls.CertificateVerificationError
		if !errors.As(err, &certErr) {
			t.Fatalf("Redis 未按预期验证证书链，错误类型为 %T", err)
		}
	})

	for _, tc := range []struct {
		name, host, extra string
	}{
		{"PostgreSQL rejects untrusted certificate", "127.0.0.1", ""},
		{"PostgreSQL rejects wrong hostname", "localhost", "extra: 'sslrootcert=" + root + "', "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			port := postgresTLSFixture(t, server.TLS)
			content := strings.Replace(releaseFixture, "host: db.example.org", tc.extra+"host: "+tc.host+", port: '"+port+"'", 1)
			if err := loadReleaseFixture(t, content); err != nil {
				t.Fatal(err)
			}
			group, err := gdb.GetConfigGroup(gdb.DefaultGroupName)
			if err != nil {
				t.Fatal(err)
			}
			db, err := new(pgsql.Driver).Open(&group[0])
			if err != nil {
				t.Fatal("PostgreSQL 连接参数无效")
			}
			defer db.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			err = db.PingContext(ctx)
			var certErr *tls.CertificateVerificationError
			if !errors.As(err, &certErr) {
				t.Fatalf("PostgreSQL 未按预期验证服务端证书，错误类型为 %T", err)
			}
			if tc.host == "localhost" {
				var hostnameErr x509.HostnameError
				if !errors.As(certErr, &hostnameErr) {
					t.Fatal("信任 CA 后仍须拒绝主机名不匹配的证书")
				}
			}
		})
	}
}

// PostgreSQL 协议在 TLS 握手之前有一个八字节 SSLRequest。
func postgresTLSFixture(t *testing.T, config *tls.Config) string {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		var request [8]byte
		if _, err := io.ReadFull(conn, request[:]); err != nil || binary.BigEndian.Uint32(request[4:]) != 80877103 {
			return
		}
		if _, err := conn.Write([]byte("S")); err == nil {
			_ = tls.Server(conn, config).Handshake()
		}
	}()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	return port
}

func TestRedisStartupProbeDeadline(t *testing.T) {
	for _, tlsEnabled := range []bool{false, true} {
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = listener.Close() })
		disconnected := make(chan error, 1)
		go func() {
			conn, err := listener.Accept()
			if err != nil {
				disconnected <- err
				return
			}
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
			_, err = io.Copy(io.Discard, conn)
			disconnected <- err
		}()
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		start := time.Now()
		err = probeRedis(ctx, gredis.Config{TLS: tlsEnabled, Address: listener.Addr().String(), ReadTimeout: time.Hour, WriteTimeout: time.Hour, DialTimeout: time.Hour})
		cancel()
		if err == nil || time.Since(start) > time.Second {
			t.Fatal("silent peer did not stop within probe deadline")
		}
		select {
		case err := <-disconnected:
			if err != nil {
				t.Fatal("probe did not close the connection", err)
			}
		case <-time.After(time.Second):
			t.Fatal("probe connection remained open after timeout")
		}
	}
}
