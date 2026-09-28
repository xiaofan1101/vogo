package agentmanager

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/agentsecret"
	systemservice "vogo/internal/service/system"
	"vogo/utility"
)

const (
	gatewayCertificateAppConfigKey    = "__vogo.internal.agent_manager.gateway_tls"
	gatewayCertificateAppConfigTable  = "shared.app_config"
	gatewayTrustStatusOperatorCheck   = "operator_verification_required"
	gatewayTrustRequirement           = "certificate_chain_must_match_embedded_agent_server_root"
	gatewayCertificateRefreshInterval = 30 * time.Second
)

var (
	errGatewayCertificateMissing       = errors.New("Agent Gateway TLS certificate is not configured")
	errGatewayCertificateRecordChanged = errors.New("Agent Gateway TLS certificate record changed during key rotation")
)

type gatewayCertificateRecord struct {
	Version               int                  `json:"version"`
	CertificatePEM        string               `json:"certificatePem"`
	PrivateKeyEnvelope    agentsecret.Envelope `json:"privateKeyEnvelope"`
	Fingerprint           string               `json:"fingerprint"`
	Subject               string               `json:"subject"`
	NotBefore             string               `json:"notBefore"`
	NotAfter              string               `json:"notAfter"`
	RootFingerprint       string               `json:"rootFingerprint"`
	ChainCertificateCount int                  `json:"chainCertificateCount"`
	UpdatedAt             string               `json:"updatedAt"`
}

func gatewayCertificateAuditSummary(record gatewayCertificateRecord) map[string]any {
	return map[string]any{
		"fingerprint":           record.Fingerprint,
		"subject":               record.Subject,
		"notBefore":             record.NotBefore,
		"notAfter":              record.NotAfter,
		"rootFingerprint":       record.RootFingerprint,
		"chainCertificateCount": record.ChainCertificateCount,
		"updatedAt":             record.UpdatedAt,
	}
}

func sealGatewayCertificateRecord(keyring agentsecret.Keyring, certificatePEM, privateKeyPEM string, updatedAt time.Time) (gatewayCertificateRecord, *tls.Certificate, error) {
	certificate, leaf, err := parseGatewayCertificatePair(certificatePEM, privateKeyPEM)
	if err != nil {
		return gatewayCertificateRecord{}, nil, err
	}
	envelope, err := agentsecret.EncryptWithKeyring(keyring, consts.DefaultTenantId, 0,
		agentsecret.PurposeGatewayTLSPrivateKey, []byte(strings.TrimSpace(privateKeyPEM)))
	if err != nil {
		return gatewayCertificateRecord{}, nil, err
	}
	digest := sha256.Sum256(leaf.Raw)
	rootFingerprint, chainCertificateCount, err := gatewayCertificateChainMetadata(certificate)
	if err != nil {
		return gatewayCertificateRecord{}, nil, err
	}
	record := gatewayCertificateRecord{
		Version: 1, CertificatePEM: strings.TrimSpace(certificatePEM), PrivateKeyEnvelope: envelope,
		Fingerprint: strings.ToUpper(hex.EncodeToString(digest[:])), Subject: leaf.Subject.String(),
		NotBefore: leaf.NotBefore.UTC().Format(time.RFC3339Nano), NotAfter: leaf.NotAfter.UTC().Format(time.RFC3339Nano),
		RootFingerprint: rootFingerprint, ChainCertificateCount: chainCertificateCount,
		UpdatedAt: updatedAt.UTC().Format(time.RFC3339Nano),
	}
	return record, certificate, nil
}

func openGatewayCertificateRecord(keyring agentsecret.Keyring, record gatewayCertificateRecord) (*tls.Certificate, bool, error) {
	if record.Version != 1 || strings.TrimSpace(record.CertificatePEM) == "" {
		return nil, false, fmt.Errorf("invalid Agent gateway TLS record")
	}
	privateKey, needsRotation, err := agentsecret.DecryptWithKeyring(keyring, consts.DefaultTenantId, 0,
		agentsecret.PurposeGatewayTLSPrivateKey, record.PrivateKeyEnvelope)
	if err != nil {
		return nil, false, fmt.Errorf("decrypt Agent gateway TLS private key: %w", err)
	}
	certificate, _, err := parseGatewayCertificatePair(record.CertificatePEM, string(privateKey))
	if err != nil {
		return nil, false, err
	}
	return certificate, needsRotation, nil
}

func (s *Service) openGatewayCertificateRecordWithRotation(ctx context.Context, keyring agentsecret.Keyring, record gatewayCertificateRecord) (*tls.Certificate, gatewayCertificateRecord, error) {
	certificate, needsRotation, err := openGatewayCertificateRecord(keyring, record)
	if err != nil || !needsRotation {
		return certificate, record, err
	}
	privateKey, _, err := agentsecret.DecryptWithKeyring(keyring, consts.DefaultTenantId, 0,
		agentsecret.PurposeGatewayTLSPrivateKey, record.PrivateKeyEnvelope)
	if err != nil {
		return nil, record, fmt.Errorf("decrypt Agent gateway TLS private key for rotation: %w", err)
	}
	defer clear(privateKey)
	rotatedEnvelope, err := agentsecret.EncryptWithKeyring(keyring, consts.DefaultTenantId, 0,
		agentsecret.PurposeGatewayTLSPrivateKey, privateKey)
	if err != nil {
		return nil, record, fmt.Errorf("rotate Agent gateway TLS private key: %w", err)
	}
	rotated := record
	rotated.PrivateKeyEnvelope = rotatedEnvelope
	stored, err := s.gatewayRecordRotator(ctx, record, rotated)
	if err != nil {
		return nil, record, fmt.Errorf("persist Agent gateway TLS private key rotation: %w", err)
	}
	if !stored {
		return nil, record, errGatewayCertificateRecordChanged
	}
	return certificate, rotated, nil
}

func parseGatewayCertificatePair(certificatePEM, privateKeyPEM string) (*tls.Certificate, *x509.Certificate, error) {
	certificatePEM = strings.TrimSpace(certificatePEM)
	privateKeyPEM = strings.TrimSpace(privateKeyPEM)
	if certificatePEM == "" || privateKeyPEM == "" {
		return nil, nil, adminInputError("Agent Gateway 服务端证书和私钥不能为空")
	}
	pair, err := tls.X509KeyPair([]byte(certificatePEM), []byte(privateKeyPEM))
	if err != nil {
		return nil, nil, publicInputWrap("Agent Gateway 服务端证书与私钥不匹配或 PEM 格式无效", err)
	}
	if len(pair.Certificate) < 2 {
		return nil, nil, adminInputError("Agent Gateway 服务端证书必须包含从叶子证书到根 CA 的完整证书链")
	}
	certificates := make([]*x509.Certificate, 0, len(pair.Certificate))
	for _, raw := range pair.Certificate {
		certificate, parseErr := x509.ParseCertificate(raw)
		if parseErr != nil {
			return nil, nil, publicInputWrap("Agent Gateway 服务端证书链无法解析", parseErr)
		}
		certificates = append(certificates, certificate)
	}
	leaf := certificates[0]
	now := time.Now().UTC()
	if now.Before(leaf.NotBefore) || !now.Before(leaf.NotAfter) {
		return nil, nil, adminInputError("Agent Gateway 服务端证书尚未生效或已过期")
	}
	if len(leaf.ExtKeyUsage) > 0 && !gatewayCertificateAllowsServerAuth(leaf.ExtKeyUsage) {
		return nil, nil, adminInputError("Agent Gateway 证书不允许用于 TLS Server Authentication")
	}
	root := certificates[len(certificates)-1]
	if !root.IsCA || !root.BasicConstraintsValid || root.CheckSignatureFrom(root) != nil {
		return nil, nil, adminInputError("Agent Gateway fullchain 的最后一张证书必须是有效的自签根 CA")
	}
	for index := 0; index < len(certificates)-1; index++ {
		if err = certificates[index].CheckSignatureFrom(certificates[index+1]); err != nil {
			return nil, nil, publicInputWrap("Agent Gateway fullchain 不是按叶子证书到根 CA 的顺序组成", err)
		}
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	intermediates := x509.NewCertPool()
	for _, certificate := range certificates[1 : len(certificates)-1] {
		intermediates.AddCert(certificate)
	}
	if _, err = leaf.Verify(x509.VerifyOptions{
		Roots: roots, Intermediates: intermediates, CurrentTime: now,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}); err != nil {
		return nil, nil, publicInputWrap("Agent Gateway fullchain 无法完成 Server Authentication 验证", err)
	}
	pair.Leaf = leaf
	return &pair, leaf, nil
}

func gatewayCertificateChainMetadata(certificate *tls.Certificate) (string, int, error) {
	if certificate == nil || len(certificate.Certificate) < 2 {
		return "", 0, fmt.Errorf("Agent Gateway verified fullchain is missing")
	}
	root, err := x509.ParseCertificate(certificate.Certificate[len(certificate.Certificate)-1])
	if err != nil {
		return "", 0, err
	}
	digest := sha256.Sum256(root.Raw)
	return strings.ToUpper(hex.EncodeToString(digest[:])), len(certificate.Certificate), nil
}

func gatewayCertificateAllowsServerAuth(usages []x509.ExtKeyUsage) bool {
	for _, usage := range usages {
		if usage == x509.ExtKeyUsageAny || usage == x509.ExtKeyUsageServerAuth {
			return true
		}
	}
	return false
}

func (s *Service) installGatewayCertificate(certificate *tls.Certificate, source string) {
	s.mu.Lock()
	s.gatewayCertificate = certificate
	s.gatewayCertificateSource = strings.TrimSpace(source)
	s.gatewayCertificateRecordVersion = ""
	s.mu.Unlock()
}

func (s *Service) installGatewayCertificateRecord(certificate *tls.Certificate, record gatewayCertificateRecord) {
	s.mu.Lock()
	s.gatewayCertificate = certificate
	s.gatewayCertificateSource = "database"
	s.gatewayCertificateRecordVersion = gatewayCertificateRecordVersion(record)
	s.mu.Unlock()
}

func (s *Service) gatewayCertificateForHandshake(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	s.mu.RLock()
	certificate := s.gatewayCertificate
	s.mu.RUnlock()
	if certificate == nil {
		return nil, fmt.Errorf("Agent Gateway TLS certificate is unavailable")
	}
	return certificate, nil
}

func managedMutualTLSConfig(getCertificate func(*tls.ClientHelloInfo) (*tls.Certificate, error)) *tls.Config {
	return &tls.Config{
		GetCertificate: getCertificate,
		ClientAuth:     tls.RequestClientCert,
		MinVersion:     tls.VersionTLS13,
		NextProtos:     []string{"http/1.1"},
	}
}

func (s *Service) loadManagedMutualTLSConfig(ctx context.Context, config Config) (*tls.Config, error) {
	record, exists, err := s.gatewayRecordLoader(ctx)
	if err != nil {
		if strings.TrimSpace(config.CertFile) == "" || strings.TrimSpace(config.KeyFile) == "" {
			return nil, gerror.Wrap(err, "读取 Agent Gateway 数据库证书失败")
		}
		g.Log().Warningf(ctx, "读取 Agent Gateway 数据库证书失败，回退到证书文件 error=%s", agentManagerLogDetail(err))
	}
	if err == nil && exists {
		keyring, keyErr := s.encryptionKeyring(ctx)
		if keyErr != nil {
			return nil, keyErr
		}
		certificate, effectiveRecord, openErr := s.openGatewayCertificateRecordWithRotation(ctx, keyring, record)
		if openErr != nil {
			return nil, gerror.Wrap(openErr, "加载 Agent Gateway 数据库证书失败")
		}
		s.installGatewayCertificateRecord(certificate, effectiveRecord)
		return managedMutualTLSConfig(s.gatewayCertificateForHandshake), nil
	}
	if strings.TrimSpace(config.CertFile) == "" || strings.TrimSpace(config.KeyFile) == "" {
		return nil, errGatewayCertificateMissing
	}
	certificatePEM, err := os.ReadFile(config.CertFile)
	if err != nil {
		return nil, gerror.Wrap(err, "读取 Agent Manager 服务端证书文件失败")
	}
	privateKeyPEM, err := os.ReadFile(config.KeyFile)
	if err != nil {
		return nil, gerror.Wrap(err, "读取 Agent Manager 服务端私钥文件失败")
	}
	certificate, _, err := parseGatewayCertificatePair(string(certificatePEM), string(privateKeyPEM))
	if err != nil {
		return nil, err
	}
	s.installGatewayCertificate(certificate, "file")
	return managedMutualTLSConfig(s.gatewayCertificateForHandshake), nil
}

func loadGatewayCertificateRecord(ctx context.Context) (gatewayCertificateRecord, bool, error) {
	var row entity.AppConfig
	err := g.DB().Ctx(ctx).TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(txCtx context.Context, tx gdb.TX) error {
		return normalizeOptionalScan(tx.Model(gatewayCertificateAppConfigTable).Safe().Ctx(txCtx).
			Where(do.AppConfig{ConfigKey: gatewayCertificateAppConfigKey, Status: 1}).Scan(&row))
	})
	if err != nil {
		return gatewayCertificateRecord{}, false, err
	}
	if row.Id == 0 {
		return gatewayCertificateRecord{}, false, nil
	}
	var record gatewayCertificateRecord
	if err := json.Unmarshal([]byte(row.ConfigValue), &record); err != nil {
		return gatewayCertificateRecord{}, true, fmt.Errorf("invalid Agent Gateway TLS database record: %w", err)
	}
	return record, true, nil
}

func storeGatewayCertificateRecord(ctx context.Context, record gatewayCertificateRecord, userID int64) error {
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	return g.DB().Ctx(ctx).TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(txCtx context.Context, tx gdb.TX) error {
		var existing entity.AppConfig
		if scanErr := normalizeOptionalScan(tx.Model(gatewayCertificateAppConfigTable).Ctx(txCtx).
			Where(do.AppConfig{ConfigKey: gatewayCertificateAppConfigKey}).LockUpdate().Scan(&existing)); scanErr != nil {
			return scanErr
		}
		if existing.Id > 0 {
			_, updateErr := tx.Model(gatewayCertificateAppConfigTable).Ctx(txCtx).Where(do.AppConfig{Id: existing.Id}).Data(do.AppConfig{
				ConfigValue: string(raw), ValueType: "encrypted-json", Status: 1,
				Remark: "Internal Agent Gateway TLS material; hidden from generic AppConfig APIs", UpdatedBy: userID,
			}).Update()
			return updateErr
		}
		_, insertErr := tx.Model(gatewayCertificateAppConfigTable).Ctx(txCtx).Data(do.AppConfig{
			Id: utility.GenID(), ConfigKey: gatewayCertificateAppConfigKey, ConfigValue: string(raw),
			ValueType: "encrypted-json", Status: 1,
			Remark:    "Internal Agent Gateway TLS material; hidden from generic AppConfig APIs",
			CreatedBy: userID, UpdatedBy: userID,
		}).Insert()
		return insertErr
	})
}

func rotateGatewayCertificateRecord(ctx context.Context, expected, rotated gatewayCertificateRecord) (bool, error) {
	raw, err := json.Marshal(rotated)
	if err != nil {
		return false, err
	}
	stored := false
	err = g.DB().Ctx(ctx).TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(txCtx context.Context, tx gdb.TX) error {
		var existing entity.AppConfig
		if scanErr := normalizeOptionalScan(tx.Model(gatewayCertificateAppConfigTable).Ctx(txCtx).
			Where(do.AppConfig{ConfigKey: gatewayCertificateAppConfigKey, Status: 1}).
			LockUpdate().Scan(&existing)); scanErr != nil {
			return scanErr
		}
		if existing.Id == 0 {
			return nil
		}
		var persisted gatewayCertificateRecord
		if unmarshalErr := json.Unmarshal([]byte(existing.ConfigValue), &persisted); unmarshalErr != nil {
			return fmt.Errorf("invalid Agent Gateway TLS database record during key rotation: %w", unmarshalErr)
		}
		if persisted != expected {
			return nil
		}
		result, updateErr := tx.Model(gatewayCertificateAppConfigTable).Ctx(txCtx).
			Where(do.AppConfig{Id: existing.Id, ConfigKey: gatewayCertificateAppConfigKey}).
			Data(do.AppConfig{ConfigValue: string(raw)}).Update()
		if updateErr != nil {
			return updateErr
		}
		affected, updateErr := result.RowsAffected()
		if updateErr != nil {
			return updateErr
		}
		stored = affected == 1
		return nil
	})
	return stored, err
}

func (s *Service) PlatformGatewayCertificateSave(ctx context.Context, certificatePEM, privateKeyPEM string) (*agentmodel.GatewayCertificateStatus, error) {
	if err := requirePlatformGatewayCertificateAccess(ctx); err != nil {
		return nil, err
	}
	s.gatewaySaveMu.Lock()
	defer s.gatewaySaveMu.Unlock()
	keyring, err := s.encryptionKeyring(ctx)
	if err != nil {
		return nil, err
	}
	record, certificate, err := sealGatewayCertificateRecord(keyring, certificatePEM, privateKeyPEM, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	if err = storeGatewayCertificateRecord(ctx, record, userIDFromContext(ctx)); err != nil {
		return nil, err
	}
	s.installGatewayCertificateRecord(certificate, record)
	if runtime := s.gatewayRuntimeStatus(); runtime.Enabled && runtime.Initialized && !runtime.Running {
		if startErr := s.startGateway(); startErr != nil {
			g.Log().Errorf(ctx, "保存 Agent Gateway 证书后启动网关失败 error=%s", agentManagerLogDetail(startErr))
		}
	}
	if auditErr := systemservice.Audit().RecordPlatform(
		ctx, "agent_gateway_certificate", "save", record.Fingerprint, nil, gatewayCertificateAuditSummary(record),
	); auditErr != nil {
		g.Log().Errorf(ctx, "记录 Agent Gateway 证书平台审计失败 fingerprint=%s error=%s", safeLogValue(record.Fingerprint), agentManagerLogDetail(auditErr))
	}
	return s.withGatewayRuntimeStatus(gatewayCertificateStatus(record, true, "database", "")), nil
}

func (s *Service) PlatformGatewayCertificateStatus(ctx context.Context) (*agentmodel.GatewayCertificateStatus, error) {
	if err := requirePlatformGatewayCertificateAccess(ctx); err != nil {
		return nil, err
	}
	record, exists, err := s.gatewayRecordLoader(ctx)
	if err != nil {
		return nil, err
	}
	if exists {
		keyring, keyErr := s.encryptionKeyring(ctx)
		if keyErr != nil {
			g.Log().Errorf(ctx, "读取 Agent Gateway 证书加密密钥失败 error=%s", agentManagerLogDetail(keyErr))
			return s.withGatewayRuntimeStatus(gatewayCertificateStatus(record, false, "database", "certificate_unavailable")), nil
		}
		_, effectiveRecord, openErr := s.openGatewayCertificateRecordWithRotation(ctx, keyring, record)
		if openErr != nil {
			g.Log().Errorf(ctx, "校验 Agent Gateway 数据库证书失败 error=%s", agentManagerLogDetail(openErr))
			return s.withGatewayRuntimeStatus(gatewayCertificateStatus(record, false, "database", "certificate_unavailable")), nil
		}
		return s.withGatewayRuntimeStatus(gatewayCertificateStatus(effectiveRecord, true, "database", "")), nil
	}
	config, configErr := loadConfig(ctx)
	if configErr != nil {
		return nil, configErr
	}
	if strings.TrimSpace(config.CertFile) == "" || strings.TrimSpace(config.KeyFile) == "" {
		return s.withGatewayRuntimeStatus(&agentmodel.GatewayCertificateStatus{Configured: false, Ready: false, Source: "none", Reason: "certificate_missing"}), nil
	}
	certificatePEM, certErr := os.ReadFile(config.CertFile)
	privateKeyPEM, keyErr := os.ReadFile(config.KeyFile)
	if certErr != nil || keyErr != nil {
		cause := certErr
		if cause == nil {
			cause = keyErr
		}
		g.Log().Errorf(ctx, "读取 Agent Gateway 文件证书失败 error=%s", agentManagerLogDetail(cause))
		return s.withGatewayRuntimeStatus(&agentmodel.GatewayCertificateStatus{Configured: true, Ready: false, Source: "file", Reason: "certificate_unavailable"}), nil
	}
	_, leaf, parseErr := parseGatewayCertificatePair(string(certificatePEM), string(privateKeyPEM))
	if parseErr != nil {
		g.Log().Errorf(ctx, "校验 Agent Gateway 文件证书失败 error=%s", agentManagerLogDetail(parseErr))
		return s.withGatewayRuntimeStatus(&agentmodel.GatewayCertificateStatus{Configured: true, Ready: false, Source: "file", Reason: "certificate_unavailable"}), nil
	}
	digest := sha256.Sum256(leaf.Raw)
	rootFingerprint, chainCertificateCount, metadataErr := gatewayCertificateChainMetadataFromPEM(string(certificatePEM), string(privateKeyPEM))
	if metadataErr != nil {
		g.Log().Errorf(ctx, "读取 Agent Gateway fullchain 元数据失败 error=%s", agentManagerLogDetail(metadataErr))
		return s.withGatewayRuntimeStatus(&agentmodel.GatewayCertificateStatus{Configured: true, Ready: false, Source: "file", Reason: "certificate_unavailable"}), nil
	}
	return s.withGatewayRuntimeStatus(&agentmodel.GatewayCertificateStatus{
		Configured: true, Ready: true, Source: "file", Fingerprint: strings.ToUpper(hex.EncodeToString(digest[:])),
		RootFingerprint: rootFingerprint, ChainCertificateCount: chainCertificateCount, ChainVerified: true,
		TrustStatus: gatewayTrustStatusOperatorCheck, TrustRequirement: gatewayTrustRequirement,
		Subject: leaf.Subject.String(), NotBefore: leaf.NotBefore.UTC().Format(time.RFC3339Nano), NotAfter: leaf.NotAfter.UTC().Format(time.RFC3339Nano),
	}), nil
}

func requirePlatformGatewayCertificateAccess(ctx context.Context) error {
	if err := requirePlatformRuntimeAccess(tenantIDFromContext(ctx)); err != nil {
		return err
	}
	return requireAllDataScope(ctx)
}

func gatewayCertificateStatus(record gatewayCertificateRecord, ready bool, source, reason string) *agentmodel.GatewayCertificateStatus {
	return &agentmodel.GatewayCertificateStatus{
		Configured: true, Ready: ready, Source: source, Reason: reason,
		Fingerprint: record.Fingerprint, Subject: record.Subject, NotBefore: record.NotBefore,
		RootFingerprint: record.RootFingerprint, ChainCertificateCount: record.ChainCertificateCount,
		ChainVerified: ready, TrustStatus: gatewayTrustStatusOperatorCheck, TrustRequirement: gatewayTrustRequirement,
		NotAfter: record.NotAfter, UpdatedAt: record.UpdatedAt,
	}
}

type gatewayRuntimeState struct {
	Enabled     bool
	Initialized bool
	Running     bool
	Address     string
	Reason      string
}

func (s *Service) gatewayRuntimeStatus() gatewayRuntimeState {
	s.mu.RLock()
	state := gatewayRuntimeState{
		Enabled: s.gatewayEnabled, Initialized: s.gatewayInitialized, Running: s.started,
		Address: strings.TrimSpace(s.config.Address), Reason: s.gatewayStartReason,
	}
	if s.listener != nil {
		state.Address = s.listener.Addr().String()
	}
	s.mu.RUnlock()
	if !state.Enabled {
		state.Reason = "gateway_disabled"
	} else if !state.Initialized {
		state.Reason = "gateway_not_initialized"
	} else if !state.Running && state.Reason == "" {
		state.Reason = "gateway_not_running"
	}
	return state
}

func (s *Service) withGatewayRuntimeStatus(status *agentmodel.GatewayCertificateStatus) *agentmodel.GatewayCertificateStatus {
	state := s.gatewayRuntimeStatus()
	status.Running = state.Running
	status.Address = state.Address
	if !state.Running {
		status.Ready = false
		if status.Reason == "" {
			status.Reason = state.Reason
		}
	}
	return status
}

func gatewayCertificateChainMetadataFromPEM(certificatePEM, privateKeyPEM string) (string, int, error) {
	certificate, _, err := parseGatewayCertificatePair(certificatePEM, privateKeyPEM)
	if err != nil {
		return "", 0, err
	}
	return gatewayCertificateChainMetadata(certificate)
}

func gatewayCertificateRecordVersion(record gatewayCertificateRecord) string {
	return strings.Join([]string{
		strings.TrimSpace(record.UpdatedAt), strings.TrimSpace(record.Fingerprint),
		strings.TrimSpace(record.RootFingerprint), fmt.Sprintf("%d", record.ChainCertificateCount),
	}, "|")
}

func (s *Service) refreshGatewayCertificateOnce(ctx context.Context) error {
	s.gatewaySaveMu.Lock()
	defer s.gatewaySaveMu.Unlock()
	s.mu.RLock()
	currentVersion := s.gatewayCertificateRecordVersion
	currentSource := s.gatewayCertificateSource
	currentCertificate := s.gatewayCertificate
	s.mu.RUnlock()
	record, exists, err := s.gatewayRecordLoader(ctx)
	if err != nil {
		loadErr := fmt.Errorf("load Agent Gateway certificate refresh record: %w", err)
		state := s.gatewayRuntimeStatus()
		if state.Enabled && state.Initialized && !state.Running && currentCertificate != nil {
			if startErr := s.startGateway(); startErr != nil {
				return errors.Join(loadErr, fmt.Errorf("restart Agent Gateway with the last valid certificate: %w", startErr))
			}
		}
		return loadErr
	}
	if !exists {
		state := s.gatewayRuntimeStatus()
		if state.Enabled && state.Initialized && !state.Running && currentCertificate != nil {
			return s.startGateway()
		}
		return nil
	}
	keyring, err := s.encryptionKeyring(ctx)
	if err != nil {
		return fmt.Errorf("resolve Agent Gateway certificate refresh keyring: %w", err)
	}
	certificate, effectiveRecord, err := s.openGatewayCertificateRecordWithRotation(ctx, keyring, record)
	if err != nil {
		return fmt.Errorf("open Agent Gateway certificate refresh record: %w", err)
	}
	version := gatewayCertificateRecordVersion(effectiveRecord)
	if currentSource == "database" && currentVersion == version {
		state := s.gatewayRuntimeStatus()
		if state.Enabled && state.Initialized && !state.Running {
			return s.startGateway()
		}
		return nil
	}
	s.installGatewayCertificateRecord(certificate, effectiveRecord)
	state := s.gatewayRuntimeStatus()
	if state.Enabled && state.Initialized && !state.Running {
		if err = s.startGateway(); err != nil {
			s.mu.Lock()
			if s.gatewayCertificateRecordVersion == version {
				s.gatewayCertificate = currentCertificate
				s.gatewayCertificateSource = currentSource
				s.gatewayCertificateRecordVersion = currentVersion
			}
			s.mu.Unlock()
			return fmt.Errorf("start Agent Gateway after certificate refresh: %w", err)
		}
	}
	return nil
}

func (s *Service) gatewayCertificateRefreshLoop(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = gatewayCertificateRefreshInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.refreshGatewayCertificateOnce(ctx); err != nil && ctx.Err() == nil {
				g.Log().Errorf(ctx, "刷新 Agent Gateway 数据库证书失败，继续使用上一张有效证书 error=%s", agentManagerLogDetail(err))
			}
		}
	}
}
