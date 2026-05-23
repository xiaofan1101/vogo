package service

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"

	v1 "vogo/api/admin/v1"
)

func TestDataIntegrationAgentShardPlannerUsesAgentSlots(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		leases := BuildDataIntegrationAgentShardPlan(DataIntegrationAgentTaskPlanInput{
			TenantId:      "default",
			TaskId:        1001,
			SourceType:    "s3",
			ShardCount:    10,
			ConfigVersion: 3,
		}, []DataIntegrationAgentCapacity{
			{AgentId: "agent-a", AvailableSlots: 2, Capabilities: []string{"s3"}},
			{AgentId: "agent-b", AvailableSlots: 4, Capabilities: []string{"s3"}},
			{AgentId: "agent-c", AvailableSlots: 8, Capabilities: []string{"kafka"}},
		})

		t.Assert(len(leases), 6)
		t.Assert(countDataIntegrationAgentLeases(leases, "agent-a"), 2)
		t.Assert(countDataIntegrationAgentLeases(leases, "agent-b"), 4)
		t.Assert(countDataIntegrationAgentLeases(leases, "agent-c"), 0)
		for _, lease := range leases {
			t.Assert(lease.TaskId, int64(1001))
			t.Assert(lease.ConfigVersion, int64(3))
			t.AssertNE(lease.ShardKey, "")
		}
	})
}

func TestDataIntegrationAgentFieldProfileMergesAcrossAgents(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runtime := NewDataIntegrationAgentRuntime()
		runtime.RecordFieldReport(DataIntegrationAgentFieldReport{
			TenantId: "default",
			TaskId:   1001,
			AgentId:  "agent-a",
			Fields: []DataIntegrationAgentFieldSample{
				{Path: "payload.user.id", Type: "string", Sample: "10001", Count: 3, NullCount: 0},
				{Path: "payload.token", Type: "string", Sample: "secret-token", Count: 1, NullCount: 0},
			},
		})
		runtime.RecordFieldReport(DataIntegrationAgentFieldReport{
			TenantId: "default",
			TaskId:   1001,
			AgentId:  "agent-b",
			Fields: []DataIntegrationAgentFieldSample{
				{Path: "payload.user.id", Type: "number", Sample: "10002", Count: 2, NullCount: 1},
			},
		})

		profiles := runtime.FieldProfiles("default", 1001)
		userId := findDataIntegrationAgentFieldProfile(profiles, "payload.user.id")
		token := findDataIntegrationAgentFieldProfile(profiles, "payload.token")

		t.Assert(userId.FieldType, "mixed")
		t.Assert(userId.Count, int64(5))
		t.Assert(userId.NullCount, int64(1))
		t.Assert(len(userId.AgentIds), 2)
		t.Assert(token.SampleValues[0], "***")
	})
}

func TestDataIntegrationAgentRuntimeTracksTaskAndShardStatus(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runtime := NewDataIntegrationAgentRuntime()
		runtime.RecordShardLeases([]DataIntegrationAgentShardLease{
			{TenantId: "default", TaskId: 1001, ShardKey: "kafka:1001:0", AgentId: "agent-a", ConfigVersion: 7},
			{TenantId: "default", TaskId: 1001, ShardKey: "kafka:1001:1", AgentId: "agent-a", ConfigVersion: 7},
			{TenantId: "default", TaskId: 1002, ShardKey: "s3:1002:0", AgentId: "agent-b", ConfigVersion: 1},
		})
		runtime.RecordMetricsReport(DataIntegrationAgentMetricsReport{
			AgentId: "agent-a",
			Tasks: []DataIntegrationAgentTaskMetric{
				{TenantId: "default", TaskId: 1001, TaskCode: "risk-kafka", SourceType: "kafka", ConfigVersion: 7, Status: "running", ReadTps: 120.5, CleanTps: 118, OutputTps: 116},
			},
			Shards: []DataIntegrationAgentShardMetric{
				{TenantId: "default", TaskId: 1001, ShardKey: "kafka:1001:0", Status: "running", Checkpoint: "partition=0,offset=42"},
			},
		})

		tasks := runtime.TaskStatuses("default", "agent-a", 0)
		shards := runtime.ShardStatuses("default", "agent-a", 1001)

		t.Assert(len(tasks), 1)
		t.Assert(tasks[0].TaskId, int64(1001))
		t.Assert(tasks[0].ShardCount, 2)
		t.Assert(tasks[0].Status, "running")
		t.Assert(tasks[0].ReadTps, 120.5)
		t.Assert(len(shards), 2)
		t.Assert(shards[0].AgentId, "agent-a")
		t.Assert(findDataIntegrationAgentShardStatus(shards, "kafka:1001:0").Checkpoint, "partition=0,offset=42")
	})
}

func TestDataIntegrationAgentFieldSnapshotOnlyChangesForNewFields(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runtime := NewDataIntegrationAgentRuntime()
		report := DataIntegrationAgentFieldReport{
			TenantId: "default",
			TaskId:   1001,
			AgentId:  "agent-a",
			Fields: []DataIntegrationAgentFieldSample{
				{Path: "payload.user.id", Type: "string", Sample: "10001", Count: 3},
			},
		}
		runtime.RecordFieldReport(report)
		first := runtime.FieldSnapshot("default", 1001)
		runtime.RecordFieldReport(report)
		second := runtime.FieldSnapshot("default", 1001)

		t.Assert(first.Version, int64(1))
		t.Assert(first.Version, second.Version)
		t.Assert(len(first.KnownFieldHashes), 1)
		t.Assert(first.KnownFieldHashes[0], DataIntegrationAgentFieldHash("payload.user.id", "string"))
		t.Assert(runtime.FieldProfiles("default", 1001)[0].Count, int64(3))
	})
}

func TestDataIntegrationAgentFieldSnapshotCarriesParseDepth(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runtime := NewDataIntegrationAgentRuntime()
		snapshot := runtime.FieldSnapshot("default", 1001, 3)

		t.Assert(snapshot.MaxParseDepth, 3)
	})
}

func TestDataIntegrationAgentRuntimeMergesWindowStatsWithoutPayload(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runtime := NewDataIntegrationAgentRuntime()
		runtime.RecordStatsReport(DataIntegrationAgentStatsReport{
			AgentId: "agent-a",
			Metrics: []DataIntegrationAgentStatsMetric{
				{TenantId: "default", TaskId: 1001, Name: "records.read", Value: 10},
				{TenantId: "default", TaskId: 1001, Name: "records.output", GroupKey: "risk-alert", Value: 3},
			},
		})
		runtime.RecordStatsReport(DataIntegrationAgentStatsReport{
			AgentId: "agent-b",
			Metrics: []DataIntegrationAgentStatsMetric{
				{TenantId: "default", TaskId: 1001, Name: "records.read", Value: 7},
			},
		})

		readMetric := runtime.stats[dataIntegrationAgentStatsKey("default", 1001, "records.read", "")]
		outputMetric := runtime.stats[dataIntegrationAgentStatsKey("default", 1001, "records.output", "risk-alert")]

		t.Assert(readMetric.Value, int64(17))
		t.Assert(len(readMetric.AgentIds), 2)
		t.Assert(outputMetric.Value, int64(3))
	})
}

func TestDataIntegrationAgentAdminApiTypesExposeRuntimeLists(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, target := range []any{
			v1.ExecutionAgentListReq{},
			v1.ExecutionAgentFieldListReq{},
			v1.DataIntegrationCleanTaskSampleReq{},
			v1.ExecutionAgentTaskListReq{},
			v1.ExecutionAgentShardListReq{},
		} {
			meta, ok := reflect.TypeOf(target).FieldByName("Meta")
			t.Assert(ok, true)
			t.AssertNE(meta.Tag.Get("path"), "")
		}
		_, ok := reflect.TypeOf(v1.ExecutionAgentFieldListReq{}).FieldByName("TaskId")
		t.Assert(ok, true)
	})
}

func TestDataIntegrationAgentEnrollSignsCertificateAndRegistersAgent(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		dir := t.TempDir()
		caCertPath := filepath.Join(dir, "agent_ca.crt")
		caKeyPath := filepath.Join(dir, "agent_ca.key")
		registryPath := filepath.Join(dir, "agent_registry.json")
		csrPem := createDataIntegrationAgentTestCSR(t, "agent-a")
		config := dataIntegrationAgentAccessConfig{
			RegistryPath: registryPath,
			CA: dataIntegrationAgentCAConfig{
				CertPath:     caCertPath,
				KeyPath:      caKeyPath,
				AutoGenerate: true,
				CommonName:   "vogo-agent-ca",
			},
			EnrollTokens: []dataIntegrationAgentEnrollToken{
				{
					Token:          "enroll-token-a",
					AutoApprove:    true,
					Capabilities:   []string{"kafka", "s3"},
					AllowedIpCidrs: []string{"127.0.0.1/32"},
					CertTTLHours:   24,
				},
			},
		}

		res, err := enrollDataIntegrationAgent(context.Background(), &v1.DataIntegrationAgentEnrollReq{
			AgentId:      "agent-a",
			Hostname:     "worker-a",
			Capabilities: []string{"kafka", "http"},
			EnrollToken:  "enroll-token-a",
			CsrPem:       csrPem,
		}, config, time.Unix(1_779_500_000, 0))

		t.AssertNil(err)
		t.Assert(res.AgentId, "agent-a")
		t.Assert(res.DispatchAllowed, true)
		t.AssertNE(res.CertificatePem, "")
		t.AssertNE(res.CaCertificatePem, "")
		registry, err := loadDataIntegrationAgentRegistry(registryPath)
		t.AssertNil(err)
		entry, ok := registry.Find("agent-a")
		t.Assert(ok, true)
		t.Assert(entry.CertificateFingerprint, res.Fingerprint)
		t.Assert(entry.AllowDispatch, true)
		t.Assert(len(entry.Capabilities), 1)
		t.Assert(entry.Capabilities[0], "kafka")
	})
}

func TestDataIntegrationAgentAuthAcceptsMtlsCertificateFromRegistry(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		dir := t.TempDir()
		csrPem := createDataIntegrationAgentTestCSR(t, "agent-a")
		config := dataIntegrationAgentAccessConfig{
			RegistryPath: filepath.Join(dir, "agent_registry.json"),
			CA: dataIntegrationAgentCAConfig{
				CertPath:     filepath.Join(dir, "agent_ca.crt"),
				KeyPath:      filepath.Join(dir, "agent_ca.key"),
				AutoGenerate: true,
			},
			EnrollTokens: []dataIntegrationAgentEnrollToken{
				{Token: "enroll-token-a", AutoApprove: true, Capabilities: []string{"kafka"}, CertTTLHours: 24},
			},
		}
		enrolled, err := enrollDataIntegrationAgent(context.Background(), &v1.DataIntegrationAgentEnrollReq{
			AgentId:      "agent-a",
			Capabilities: []string{"kafka"},
			EnrollToken:  "enroll-token-a",
			CsrPem:       csrPem,
		}, config, time.Unix(1_779_500_000, 0))
		t.AssertNil(err)
		cert := parseDataIntegrationAgentTestCertificate(t, enrolled.CertificatePem)

		grant, err := verifyDataIntegrationAgentAuth(dataIntegrationAgentAuthRequest{
			AgentId:          "agent-a",
			Path:             "/api/v1/data-integration/agent/ws",
			ClientIp:         "127.0.0.1",
			PeerCertificates: []*x509.Certificate{cert},
		}, config, time.Unix(1_779_500_001, 0), nil)

		t.AssertNil(err)
		t.Assert(grant.AgentId, "agent-a")
		t.Assert(grant.AllowDispatch, true)
		t.Assert(len(grant.Capabilities), 1)
	})
}

func TestDataIntegrationAgentAuthAcceptsCertificateSignedHeadersForLocalWs(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		dir := t.TempDir()
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		t.AssertNil(err)
		csrPem := createDataIntegrationAgentTestCSRWithKey(t, "agent-a", key)
		config := dataIntegrationAgentAccessConfig{
			RegistryPath: filepath.Join(dir, "agent_registry.json"),
			CA: dataIntegrationAgentCAConfig{
				CertPath:     filepath.Join(dir, "agent_ca.crt"),
				KeyPath:      filepath.Join(dir, "agent_ca.key"),
				AutoGenerate: true,
			},
			EnrollTokens: []dataIntegrationAgentEnrollToken{
				{Token: "enroll-token-a", AutoApprove: true, Capabilities: []string{"kafka"}, CertTTLHours: 24},
			},
		}
		enrolled, err := enrollDataIntegrationAgent(context.Background(), &v1.DataIntegrationAgentEnrollReq{
			AgentId:      "agent-a",
			Capabilities: []string{"kafka"},
			EnrollToken:  "enroll-token-a",
			CsrPem:       csrPem,
		}, config, time.Unix(1_779_500_000, 0))
		t.AssertNil(err)
		timestamp := "1779500001"
		nonce := "nonce-a"
		path := "/api/v1/data-integration/agent/ws"
		signature := signDataIntegrationAgentCertificateRequest(key, "agent-a", timestamp, nonce, path)

		grant, err := verifyDataIntegrationAgentAuth(dataIntegrationAgentAuthRequest{
			AgentId:                "agent-a",
			Timestamp:              timestamp,
			Nonce:                  nonce,
			Path:                   path,
			ClientIp:               "127.0.0.1",
			CertificateFingerprint: enrolled.Fingerprint,
			Signature:              signature,
		}, config, time.Unix(1_779_500_001, 0), func(key string, expiresAt time.Time) bool {
			return true
		})

		t.AssertNil(err)
		t.Assert(grant.AgentId, "agent-a")
	})
}

func TestDataIntegrationAgentAuthRejectsUnregisteredCertificate(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		_, cert := createDataIntegrationAgentTestCertificate(t, "agent-a")
		config := dataIntegrationAgentAccessConfig{
			ClockSkewSeconds: 300,
			RegistryPath:     filepath.Join(t.TempDir(), "agent_registry.json"),
		}

		_, err := verifyDataIntegrationAgentAuth(dataIntegrationAgentAuthRequest{
			AgentId:          "agent-a",
			Path:             "/api/v1/data-integration/agent/ws",
			PeerCertificates: []*x509.Certificate{cert},
		}, config, time.Unix(1_779_500_000, 0), nil)

		t.AssertNE(err, nil)
	})
}

func TestDataIntegrationAgentAuthRejectsReplayNonce(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		dir := t.TempDir()
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		t.AssertNil(err)
		csrPem := createDataIntegrationAgentTestCSRWithKey(t, "agent-a", key)
		config := dataIntegrationAgentAccessConfig{
			RegistryPath:     filepath.Join(dir, "agent_registry.json"),
			ClockSkewSeconds: 300,
			CA: dataIntegrationAgentCAConfig{
				CertPath:     filepath.Join(dir, "agent_ca.crt"),
				KeyPath:      filepath.Join(dir, "agent_ca.key"),
				AutoGenerate: true,
			},
			EnrollTokens: []dataIntegrationAgentEnrollToken{
				{Token: "enroll-token-a", AutoApprove: true, Capabilities: []string{"kafka"}, CertTTLHours: 24},
			},
		}
		enrolled, err := enrollDataIntegrationAgent(context.Background(), &v1.DataIntegrationAgentEnrollReq{
			AgentId:      "agent-a",
			Capabilities: []string{"kafka"},
			EnrollToken:  "enroll-token-a",
			CsrPem:       csrPem,
		}, config, time.Unix(1_779_500_000, 0))
		t.AssertNil(err)
		timestamp := "1779500001"
		nonce := "nonce-a"
		req := dataIntegrationAgentAuthRequest{
			AgentId:                "agent-a",
			Timestamp:              timestamp,
			Nonce:                  nonce,
			Path:                   "/api/v1/data-integration/agent/ws",
			CertificateFingerprint: enrolled.Fingerprint,
			Signature:              signDataIntegrationAgentCertificateRequest(key, "agent-a", timestamp, nonce, "/api/v1/data-integration/agent/ws"),
		}

		_, err = verifyDataIntegrationAgentAuth(req, config, time.Unix(1_779_500_001, 0), func(key string, expiresAt time.Time) bool { return false })

		t.AssertNE(err, nil)
	})
}

func TestDataIntegrationAgentHelloUsesServerWhitelistCapabilities(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		payload := dataIntegrationAgentHelloPayload{
			AgentId:      "agent-a",
			Hostname:     "worker-a",
			Version:      "0.1.0",
			Capabilities: []string{"kafka", "s3", "http"},
		}
		payload.Slots.Total = 8
		payload.Slots.Available = 8
		grant := dataIntegrationAgentAccessGrant{
			AgentId:       "agent-a",
			AllowDispatch: false,
			Capabilities:  []string{"kafka", "s3"},
		}

		accepted, dispatchAllowed, err := authorizeDataIntegrationAgentHello(payload, grant)

		t.AssertNil(err)
		t.Assert(dispatchAllowed, false)
		t.Assert(len(accepted.Capabilities), 2)
		t.Assert(accepted.Capabilities[0], "kafka")
		t.Assert(accepted.Capabilities[1], "s3")
	})
}

func createDataIntegrationAgentTestCSR(t *gtest.T, agentId string) string {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	t.AssertNil(err)
	return createDataIntegrationAgentTestCSRWithKey(t, agentId, key)
}

func createDataIntegrationAgentTestCSRWithKey(t *gtest.T, agentId string, key *rsa.PrivateKey) string {
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: agentId},
	}, key)
	t.AssertNil(err)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr}))
}

func createDataIntegrationAgentTestCertificate(t *gtest.T, agentId string) (*rsa.PrivateKey, *x509.Certificate) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	t.AssertNil(err)
	template := &x509.Certificate{
		SerialNumber:          dataIntegrationAgentSerialNumber(),
		Subject:               pkix.Name{CommonName: agentId},
		NotBefore:             time.Now().Add(-time.Minute),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	t.AssertNil(err)
	cert, err := x509.ParseCertificate(certDER)
	t.AssertNil(err)
	return key, cert
}

func parseDataIntegrationAgentTestCertificate(t *gtest.T, certPem string) *x509.Certificate {
	block, _ := pem.Decode([]byte(certPem))
	t.AssertNE(block, nil)
	cert, err := x509.ParseCertificate(block.Bytes)
	t.AssertNil(err)
	return cert
}

func TestDataIntegrationAgentRegistryPersistsToFile(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		path := filepath.Join(t.TempDir(), "agent_registry.json")
		registry := dataIntegrationAgentRegistry{}
		registry.Upsert(dataIntegrationAgentRegistryEntry{
			AgentId:                "agent-a",
			CertificateFingerprint: "fingerprint-a",
			AllowDispatch:          true,
		})
		t.AssertNil(saveDataIntegrationAgentRegistry(path, registry))

		loaded, err := loadDataIntegrationAgentRegistry(path)
		t.AssertNil(err)
		entry, ok := loaded.Find("agent-a")
		t.Assert(ok, true)
		t.Assert(entry.CertificateFingerprint, "fingerprint-a")
		raw, err := os.ReadFile(path)
		t.AssertNil(err)
		t.AssertNE(string(raw), "")
	})
}

func countDataIntegrationAgentLeases(leases []DataIntegrationAgentShardLease, agentId string) int {
	count := 0
	for _, lease := range leases {
		if lease.AgentId == agentId {
			count++
		}
	}
	return count
}

func findDataIntegrationAgentFieldProfile(profiles []DataIntegrationAgentFieldProfile, path string) DataIntegrationAgentFieldProfile {
	for _, profile := range profiles {
		if profile.FieldPath == path {
			return profile
		}
	}
	return DataIntegrationAgentFieldProfile{}
}

func findDataIntegrationAgentShardStatus(items []DataIntegrationAgentShardStatus, shardKey string) DataIntegrationAgentShardStatus {
	for _, item := range items {
		if item.ShardKey == shardKey {
			return item
		}
	}
	return DataIntegrationAgentShardStatus{}
}
