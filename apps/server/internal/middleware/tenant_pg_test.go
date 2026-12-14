package middleware

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcfg"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/consts"
	smsController "vogo/internal/controller/admin/sms"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	notificationchannel "vogo/internal/service/notification/channel"
	smsservice "vogo/internal/service/sms"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 请求事务里登记的提交后动作（例如清缓存）在提交成功后才执行，此时其他连接已能读到新数据；回滚时不执行。
func TestAfterCommitActionsRunOnceTheRequestTransactionCommitsPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL regression tests")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restore() })
	ctx := context.Background()
	tenantID := "commit_" + strconv.FormatInt(snowflake.GenID(), 10)
	t.Cleanup(func() { _, _ = g.DB().Exec(ctx, "DELETE FROM public.tenant WHERE id=$1", tenantID) })

	visible := false
	err = runInRequestTransaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.Exec("INSERT INTO public.tenant (id, name, status) VALUES ($1, 'after commit', 1)", tenantID); err != nil {
			return err
		}
		tenancy.AfterCommit(ctx, func(context.Context) {
			count, _ := g.DB().GetCount(context.Background(), "SELECT COUNT(*) FROM public.tenant WHERE id=$1", tenantID)
			visible = count == 1
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !visible {
		t.Fatal("the after-commit action must run after the data is committed")
	}

	ran := false
	failure := errors.New("rolled back")
	err = runInRequestTransaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenancy.AfterCommit(ctx, func(context.Context) { ran = true })
		return failure
	})
	if !errors.Is(err, failure) || ran {
		t.Fatalf("a rolled back request must not run after-commit actions, err=%v ran=%v", err, ran)
	}
}

// HTTP 请求事务设置租户隔离时同时设置语句超时（请求上下文由 RequestStatementTimeout 中间件标记）；没有标记时不设置。
func TestRequestTransactionSetsStatementTimeoutPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL regression tests")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restore() })
	show := func(ctx context.Context) string {
		var timeout string
		err := runInRequestTransaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			if err := tenancy.SetTenantScopeTx(ctx, tx, "default"); err != nil {
				return err
			}
			searchPath, err := tx.GetValue("SHOW search_path")
			if err != nil {
				return err
			}
			// 先找平台租户自己的分区，再找 shared 下的父表和 public 的平台表。
			if want := tenancy.TenantSchema("default") + ", shared, public, pg_temp"; searchPath.String() != want {
				return fmt.Errorf("tenant search_path = %q, want %q", searchPath.String(), want)
			}
			value, err := tx.GetValue("SHOW statement_timeout")
			timeout = value.String()
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return timeout
	}
	if got := show(tenancy.WithRequestStatementTimeout(context.Background())); got != "30s" {
		t.Fatalf("request transaction statement_timeout = %q, want 30s", got)
	}
	if got := show(context.Background()); got == "30s" {
		t.Fatal("a transaction without the request marker must keep the database default")
	}
}

// Exercise the real HTTP controller and TenantResolver together. A service-only
// transaction test cannot detect an ambient request transaction swallowing commits.
func TestSMSSendCommitsIntentBeforeHTTPAndPreservesOutcomePostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires isolated PostgreSQL integration database")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := restore(); err != nil {
			t.Error(err)
		}
	})
	for _, test := range []struct {
		name           string
		providerStatus int
		want           string
		failure        string
	}{
		{"sent", http.StatusOK, "sent", ""},
		{"rejected", http.StatusBadRequest, "failed", ""},
		{"unknown", http.StatusServiceUnavailable, "unknown", ""},
		{"client_cancelled", http.StatusOK, "unknown", "cancel"},
		{"provider_processed_then_disconnected", http.StatusOK, "unknown", "disconnect"},
		{"finalize_database_timeout", http.StatusOK, "sending", "finalize"},
		{"ambient_transaction_rejected", http.StatusOK, "", "ambient"},
	} {
		t.Run(test.name, func(t *testing.T) {
			tenant := fmt.Sprintf("sms_tx_%d", snowflake.GenID())
			requestID := "sms-regression-" + guid.S()
			var calls atomic.Int32
			var intentCommitted atomic.Bool
			accepted := make(chan struct{}, 1)
			blocked := make(chan gdb.TX, 1)
			gatewayErrors := make(chan error, 1)
			lockCtx, cancelLock := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancelLock()
			defer func() {
				select {
				case tx := <-blocked:
					_ = tx.Rollback()
				default:
				}
			}()
			gateway := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				// Reading the complete body models a supplier that has already received
				// and processed the message before losing its acknowledgement.
				if _, err := io.Copy(io.Discard, r.Body); err != nil {
					gatewayErrors <- err
					return
				}
				// This independent connection cannot see an uncommitted request transaction.
				count, queryErr := g.DB().GetValue(context.Background(), "SELECT count(*) FROM shared.sms_send_log WHERE tenant_id=$1 AND request_id=$2 AND status='sending'", tenant, requestID)
				intentCommitted.Store(queryErr == nil && count.Int() == 1)
				switch test.failure {
				case "cancel":
					accepted <- struct{}{}
					select {
					case <-r.Context().Done():
					case <-time.After(8 * time.Second):
						gatewayErrors <- errors.New("provider request did not receive client cancellation")
					}
					return
				case "disconnect":
					conn, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						gatewayErrors <- err
						return
					}
					_ = conn.Close()
					return
				case "finalize":
					// Hold only this fixture's committed row. The independent finalizer
					// must reach its bounded DB deadline without erasing the send intent.
					tx, err := g.DB().Begin(lockCtx)
					if err == nil {
						_, err = tx.GetValue("SELECT id FROM shared.sms_send_log WHERE tenant_id=$1 AND request_id=$2 FOR UPDATE", tenant, requestID)
					}
					if err != nil {
						if tx != nil {
							_ = tx.Rollback()
						}
						gatewayErrors <- err
						w.WriteHeader(http.StatusInternalServerError)
						return
					}
					blocked <- tx
				}
				w.WriteHeader(test.providerStatus)
				_, _ = w.Write([]byte(`{"messageId":"fixture-message"}`))
			}))
			t.Cleanup(gateway.Close)
			previousTransport := http.DefaultTransport
			transport := previousTransport.(*http.Transport).Clone()
			roots := x509.NewCertPool()
			roots.AddCert(gateway.Certificate())
			// Keep the real outbound URL validation and HTTPS request path, but route
			// this fixture address exclusively to the local gateway; never dial it.
			const endpoint = "https://8.8.8.8/sms-test"
			transport.DialTLSContext = func(ctx context.Context, network, address string) (net.Conn, error) {
				if address != "8.8.8.8:443" {
					return nil, fmt.Errorf("unexpected fixture destination %q", address)
				}
				dialer := &tls.Dialer{Config: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: "127.0.0.1"}}
				return dialer.DialContext(ctx, network, gateway.Listener.Addr().String())
			}
			http.DefaultTransport = transport
			t.Cleanup(func() { http.DefaultTransport = previousTransport; transport.CloseIdleConnections() })
			config, _ := json.Marshal(map[string]any{
				"tenant": map[string]any{"mode": "saas"},
			})
			adapter, err := gcfg.NewAdapterContent(string(config))
			if err != nil {
				t.Fatal(err)
			}
			previous := g.Cfg().GetAdapter()
			g.Cfg().SetAdapter(adapter)
			t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
			if _, err := dao.Tenant.Ctx(context.Background()).Data(do.Tenant{Id: tenant, Name: "SMS transaction regression", Status: 1}).Insert(); err != nil {
				t.Fatal(err)
			}
			pgtest.UseTenantPartitions(t, tenant)
			t.Cleanup(func() {
				for _, query := range []string{
					"DELETE FROM shared.sms_send_log WHERE tenant_id=$1",
					"DELETE FROM shared.notification_channel WHERE tenant_id=$1",
					"DELETE FROM shared.sms_template WHERE tenant_id=$1",
					"DELETE FROM public.tenant WHERE id=$1",
				} {
					if _, err := g.DB().Exec(context.Background(), query, tenant); err != nil {
						t.Error(err)
					}
				}
			})
			ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant})
			templateID, channelID := snowflake.GenID(), snowflake.GenID()
			settings, err := envelope.EncryptJSONObject(ctx, tenant, channelID, notificationchannel.NotificationChannelPurpose, map[string]any{"provider": "http", "endpoint": endpoint, "token": "test-gateway-token"})
			if err != nil {
				t.Fatal(err)
			}
			err = tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
				if _, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Data(do.SmsTemplate{Id: templateID, TenantId: tenant, Code: "transaction-test", Name: "回归", Content: "测试消息", Status: 1}).Insert(); err != nil {
					return err
				}
				_, err := dao.NotificationChannel.Ctx(ctx).TX(tx).Data(do.NotificationChannel{Id: channelID, TenantId: tenant, Channel: "sms", Status: 1, Settings: gjson.New(settings)}).Insert()
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			server := g.Server(guid.S())
			server.SetDumpRouterMap(false)
			if err := server.SetListener(listener); err != nil {
				t.Fatal(err)
			}
			server.Group("/api/v1/admin/sms", func(group *ghttp.RouterGroup) {
				group.Middleware(ResponseHandler, func(r *ghttp.Request) {
					// Trusted authentication fixture; actual controller and tenant boundary remain intact.
					r.SetCtxVar(consts.CtxKeyTenantId, tenant)
					r.Middleware.Next()
				}, TenantResolver)
				group.Bind(smsController.SMS.Send)
			})
			if err := server.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = server.Shutdown() })
			input := model.SmsSendInput{TemplateId: templateID, RequestId: requestID, Phone: "+8613800000000", Variables: map[string]string{}}
			if test.failure == "ambient" {
				err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, _ gdb.TX) error {
					_, err := smsservice.SMS().Send(ctx, &input)
					if err == nil || !strings.Contains(err.Error(), "cannot run inside a transaction") {
						return fmt.Errorf("ambient transaction not rejected by guard: %v", err)
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				count, err := g.DB().GetValue(context.Background(), "SELECT count(*) FROM shared.sms_send_log WHERE tenant_id=$1 AND request_id=$2", tenant, requestID)
				if err != nil || count.Int() != 0 || calls.Load() != 0 {
					t.Fatalf("guard allowed effects: logs=%v calls=%d err=%v", count, calls.Load(), err)
				}
				return
			}
			payload, _ := json.Marshal(input)
			client := &http.Client{Timeout: 15 * time.Second}
			endpointURL := fmt.Sprintf("http://127.0.0.1:%d/api/v1/admin/sms/send", server.GetListenedPort())
			for attempt := 0; attempt < 2; attempt++ {
				if test.failure == "cancel" && attempt == 0 {
					requestCtx, cancel := context.WithCancel(context.Background())
					defer cancel()
					request, _ := http.NewRequestWithContext(requestCtx, http.MethodPost, endpointURL, bytes.NewReader(payload))
					request.Header.Set("Content-Type", "application/json")
					finished := make(chan error, 1)
					go func() {
						response, err := client.Do(request)
						if response != nil {
							_ = response.Body.Close()
						}
						finished <- err
					}()
					select {
					case <-accepted:
					case <-time.After(5 * time.Second):
						t.Fatal("supplier did not receive the request")
					}
					cancel()
					if err := <-finished; !errors.Is(err, context.Canceled) {
						t.Fatalf("client did not observe cancellation: %v", err)
					}
					waitForSMSTransactionStatus(t, tenant, requestID, test.want)
					continue
				}
				response, err := client.Post(endpointURL, "application/json", bytes.NewReader(payload))
				if err != nil {
					t.Fatal(err)
				}
				var body map[string]any
				decodeErr := json.NewDecoder(response.Body).Decode(&body)
				_ = response.Body.Close()
				if decodeErr != nil {
					t.Fatal(decodeErr)
				}
				if test.failure == "finalize" && attempt == 0 {
					if code, ok := body["code"].(float64); !ok || code == 0 {
						t.Fatalf("failed finalization returned success: %v", body)
					}
					select {
					case tx := <-blocked:
						if err := tx.Rollback(); err != nil {
							t.Fatal(err)
						}
					default:
						t.Fatal("database finalization fault was not installed")
					}
				}
				status, err := g.DB().GetValue(context.Background(), "SELECT status FROM shared.sms_send_log WHERE tenant_id=$1 AND request_id=$2", tenant, requestID)
				if err != nil {
					t.Fatal(err)
				}
				if status.String() != test.want {
					t.Fatalf("attempt %d: persisted status=%q want=%q, HTTP=%d body=%v", attempt, status.String(), test.want, response.StatusCode, body)
				}
			}
			if !intentCommitted.Load() {
				t.Fatal("gateway called before sending intent was committed")
			}
			if calls.Load() != 1 {
				t.Fatalf("idempotent retry sent %d provider requests, want 1", calls.Load())
			}
			select {
			case err := <-gatewayErrors:
				t.Fatal(err)
			default:
			}
		})
	}
}

func waitForSMSTransactionStatus(t *testing.T, tenant, requestID, want string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		status, err := g.DB().GetValue(ctx, "SELECT status FROM shared.sms_send_log WHERE tenant_id=$1 AND request_id=$2", tenant, requestID)
		if err != nil {
			t.Fatal(err)
		}
		if status.String() == want {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("SMS finalization did not persist after client cancellation: status=%q want=%q", status.String(), want)
		case <-ticker.C:
		}
	}
}

// 租户解析确定请求的租户后要同步进业务上下文：没有登录令牌、只靠 X-Tenant-Id 访问的接口（例如登录页的租户配置），
// 服务也只从 bizctx 读租户，没同步时会落到平台租户。
func TestTenantResolverSynchronizesTenantIntoBusinessContextPostgres(t *testing.T) {
	configureAdminAuth(t)
	tenantID := pgtest.NewTenant(t)
	url := serveMiddlewares(t, writeBusinessIdentity, ResponseHandler, TenantResolver)

	if got := requestWithIdentity(t, url, "", tenantID); got.status != http.StatusOK || got.body != tenantID+"|0|" {
		t.Fatalf("business identity after TenantResolver = %d %q, want tenant %s", got.status, got.body, tenantID)
	}
}

// 已软删除的租户（在回收站里、还没彻底清除）不能再通过租户解析：请求按租户不存在拒绝，不进入业务处理。
func TestTenantResolverRejectsSoftDeletedTenantPostgres(t *testing.T) {
	configureAdminAuth(t)
	tenantID := pgtest.NewTenant(t)
	url := serveMiddlewares(t, writeBusinessIdentity, ResponseHandler, TenantResolver)
	if got := requestWithIdentity(t, url, "", tenantID); got.status != http.StatusOK {
		t.Fatalf("an active tenant was rejected: %d %q", got.status, got.body)
	}

	if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant SET deleted_at = NOW() WHERE id = $1", tenantID); err != nil {
		t.Fatal(err)
	}
	got := requestWithIdentity(t, url, "", tenantID)
	if got.Code != consts.CodeNoPermission || got.Reason != "tenant.not_found" {
		t.Fatalf("a soft-deleted tenant was resolved: %d %q", got.status, got.body)
	}
}
