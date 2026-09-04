package agentmanager

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/security/agentsecret"
	"vogo/internal/testutil/pgtest"
)

func TestMain(m *testing.M) {
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "configure PostgreSQL integration database: %v\n", err)
		os.Exit(1)
	}
	code := m.Run()
	if err = restore(); err != nil {
		fmt.Fprintf(os.Stderr, "restore PostgreSQL integration database configuration: %v\n", err)
		code = 1
	}
	os.Exit(code)
}

func TestEnrollAgentCreatesNodeCredentialAndConfiguredCertificate(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	base := time.Now().UnixNano() / 100
	environmentID, configurationID, authorityID := base+1, base+2, base+3
	environmentCode := fmt.Sprintf("enroll-%d", environmentID)
	agentID := fmt.Sprintf("enroll-agent-%d", environmentID)
	pendingAgentID := fmt.Sprintf("pending-agent-%d", environmentID)
	machineID := fmt.Sprintf("machine-%d", environmentID)
	cleanup := func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM public.agent_identity_locator WHERE tenant_id='default' AND runtime_environment_id=$1", environmentID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_node_certificate WHERE tenant_id='default' AND runtime_environment_id=$1", environmentID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_node WHERE tenant_id='default' AND runtime_environment_id=$1", environmentID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_enrollment_ticket WHERE tenant_id='default' AND runtime_environment_id=$1", environmentID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_certificate_authority WHERE tenant_id='default' AND id=$1", authorityID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_configuration WHERE tenant_id='default' AND id=$1", configurationID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_runtime_environment WHERE tenant_id='default' AND id=$1", environmentID)
	}
	cleanup()
	t.Cleanup(cleanup)

	const masterKey = "0123456789abcdef0123456789abcdef"
	t.Setenv("VOGO_AGENT_MANAGER_AES_KEY", masterKey)
	ca, caKey := testCertificateAuthority(t)
	caKeyDER, err := x509.MarshalPKCS8PrivateKey(caKey)
	if err != nil {
		t.Fatal(err)
	}
	caKeyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: caKeyDER})
	envelope, err := agentsecret.EncryptWithKeyring(agentsecret.Keyring{
		PrimaryID: "v1", Primary: []byte(masterKey), Previous: map[string][]byte{},
	}, "default", authorityID, agentsecret.PurposeCAPrivateKey, caKeyPEM)
	if err != nil {
		t.Fatal(err)
	}
	ticketID := base + 4
	expiresAt := time.Now().UTC().Add(30 * time.Minute).Truncate(time.Second)
	token, tokenHash, err := issueEnrollmentTicketToken("default", configurationID, ticketID, expiresAt)
	if err != nil {
		t.Fatal(err)
	}
	settingsJSON, err := json.Marshal(storeEnrollmentSettings(map[string]any{"diagnosticIntervalSeconds": 30}, authorityID, 17))
	if err != nil {
		t.Fatal(err)
	}
	caPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Raw}))
	if _, err = g.DB().Exec(ctx, `INSERT INTO shared.agent_runtime_environment
		(id,tenant_id,code,name,status) VALUES($1,'default',$2,'enrollment integration','enabled')`, environmentID, environmentCode); err != nil {
		t.Fatal(err)
	}
	if _, err = g.DB().Exec(ctx, `INSERT INTO shared.agent_configuration
		(id,tenant_id,runtime_environment_id,agent_type,route_strategy,block_strategy,max_concurrency,settings,status)
		VALUES($1,'default',$2,'task','round_robin','serial',10,$3::jsonb,'enabled')`, configurationID, environmentID, string(settingsJSON)); err != nil {
		t.Fatal(err)
	}
	service := New()
	if err = service.withTenant(ctx, "default", func(txCtx context.Context, tx gdb.TX) error {
		_, insertErr := tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).Data(do.AgentCertificateAuthority{
			Id: authorityID, TenantId: "default", RuntimeEnvironmentId: environmentID,
			Name: "enrollment CA", CertificatePem: caPEM, PrivateKeyCiphertext: gjson.New(envelope),
			Fingerprint: x509Fingerprint(ca), SerialNumber: ca.SerialNumber.String(),
			NotBefore: gtime.New(ca.NotBefore), NotAfter: gtime.New(ca.NotAfter), Status: "enabled",
		}).Insert()
		return insertErr
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = g.DB().Exec(ctx, `INSERT INTO shared.agent_enrollment_ticket
		(id,tenant_id,runtime_environment_id,configuration_id,token_hash,expires_at,status)
		VALUES($1,'default',$2,$3,$4,$5,'issued')`, ticketID, environmentID, configurationID, tokenHash, expiresAt); err != nil {
		t.Fatal(err)
	}

	agentKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	csrPEM := enrollmentCSRPEM(t, agentKey, agentID)
	result, err := service.EnrollAgent(ctx, token, "default", environmentCode, machineID, agentmodel.AgentTypeTask, agentID,
		agentEnrollmentRequest{Name: "integration Agent", CSRPEM: csrPEM})
	if err != nil {
		t.Fatal(err)
	}
	if result.BearerToken == "" {
		t.Fatal("automatic enrollment returned an empty node credential")
	}
	certificate, err := parseSingleCertificate(result.CertificatePEM)
	if err != nil {
		t.Fatal(err)
	}
	if !publicKeysEqual(certificate.PublicKey, &agentKey.PublicKey) {
		t.Fatal("issued certificate does not contain the Agent-owned public key")
	}
	if remaining := time.Until(certificate.NotAfter); remaining < 16*24*time.Hour || remaining > 18*24*time.Hour {
		t.Fatalf("configured 17-day certificate validity was not applied: remaining=%s", remaining)
	}

	var counts struct {
		Nodes        int `json:"nodes"`
		Certificates int `json:"certificates"`
		Locators     int `json:"locators"`
		Tickets      int `json:"tickets"`
	}
	if err = g.DB().Raw(`SELECT
		(SELECT COUNT(*) FROM shared.agent_node WHERE tenant_id='default' AND runtime_environment_id=$1 AND agent_id=$2 AND machine_id=$3 AND status='offline') AS nodes,
		(SELECT COUNT(*) FROM shared.agent_node_certificate WHERE tenant_id='default' AND runtime_environment_id=$1 AND status='enabled') AS certificates,
		(SELECT COUNT(*) FROM public.agent_identity_locator WHERE tenant_id='default' AND runtime_environment_id=$1 AND status='active') AS locators,
		(SELECT COUNT(*) FROM shared.agent_enrollment_ticket WHERE tenant_id='default' AND id=$4 AND status='consumed' AND used_machine_id=$3 AND used_agent_id=$2) AS tickets`,
		environmentID, agentID, machineID, ticketID).Scan(&counts); err != nil {
		t.Fatal(err)
	}
	if counts.Nodes != 1 || counts.Certificates != 1 || counts.Locators != 1 || counts.Tickets != 1 {
		t.Fatalf("automatic enrollment persistence=%#v", counts)
	}

	pendingKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pendingResult, err := service.EnrollAgent(ctx, "", "default", environmentCode, machineID,
		agentmodel.AgentTypeTask, pendingAgentID,
		agentEnrollmentRequest{Name: "pending integration Agent", CSRPEM: enrollmentCSRPEM(t, pendingKey, pendingAgentID)})
	if err != nil {
		t.Fatal(err)
	}
	if pendingResult.BearerToken == "" {
		t.Fatal("ticketless enrollment returned an empty pending credential")
	}
	var pending struct {
		NodeStatus    string `json:"node_status"`
		LocatorStatus string `json:"locator_status"`
	}
	if err = g.DB().Raw(`SELECT n.status AS node_status,l.status AS locator_status
		FROM shared.agent_node n JOIN public.agent_identity_locator l
		  ON l.tenant_id=n.tenant_id AND l.node_id=n.id
		WHERE n.tenant_id='default' AND n.runtime_environment_id=$1 AND n.machine_id=$2 AND n.agent_id=$3`,
		environmentID, machineID, pendingAgentID).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending.NodeStatus != "pending" || pending.LocatorStatus != "disabled" {
		t.Fatalf("ticketless enrollment activated before approval: %#v", pending)
	}
}

func enrollmentCSRPEM(t *testing.T, key *ecdsa.PrivateKey, agentID string) string {
	t.Helper()
	raw, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: agentID},
	}, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: raw}))
}
