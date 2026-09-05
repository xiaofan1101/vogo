package agentmanager

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	coreModel "vogo/internal/model"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/agentsecret"
	"vogo/internal/service/audituser"
	"vogo/internal/utility/batchids"
	"vogo/utility"
)

func (s *Service) encryptionKey(ctx context.Context) ([]byte, error) {
	keyring, err := s.encryptionKeyring(ctx)
	if err != nil {
		return nil, err
	}
	return append([]byte(nil), keyring.Primary...), nil
}

func (s *Service) encryptionKeyring(ctx context.Context) (agentsecret.Keyring, error) {
	s.secretMu.Lock()
	defer s.secretMu.Unlock()
	if len(s.secretKeys.Primary) > 0 {
		return cloneAgentSecretKeyring(s.secretKeys), nil
	}
	keyring, err := agentsecret.ResolveKeyring(ctx)
	if err != nil {
		return agentsecret.Keyring{}, err
	}
	s.secretKeys = cloneAgentSecretKeyring(keyring)
	return cloneAgentSecretKeyring(keyring), nil
}

func cloneAgentSecretKeyring(keyring agentsecret.Keyring) agentsecret.Keyring {
	result := agentsecret.Keyring{PrimaryID: keyring.PrimaryID, Primary: append([]byte(nil), keyring.Primary...), Previous: make(map[string][]byte, len(keyring.Previous))}
	for id, key := range keyring.Previous {
		result.Previous[id] = append([]byte(nil), key...)
	}
	return result
}

func (s *Service) CertificateAuthorityList(ctx context.Context, input agentmodel.CertificateAuthorityListInput) (*agentmodel.CertificateAuthorityListOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	tenantID := tenantIDFromContext(ctx)
	page, pageSize := normalizePage(input.Page, input.PageSize)
	model := dao.AgentCertificateAuthority.Ctx(ctx).As("a").
		LeftJoin(dao.AgentRuntimeEnvironment.Table()+" e", "e.tenant_id=a.tenant_id AND e.id=a.runtime_environment_id AND e.deleted_at IS NULL").
		Where("a.tenant_id", tenantID).Where("a.deleted_at IS NULL")
	if input.EnvironmentId > 0 {
		model = model.Where("a.runtime_environment_id", input.EnvironmentId)
	}
	if value := strings.TrimSpace(input.Status); value != "" {
		model = model.Where("a.status", value)
	}
	total, err := model.Clone().Count()
	if err != nil {
		return nil, err
	}
	var rows []struct {
		entity.AgentCertificateAuthority
		EnvironmentCode string `json:"environment_code"`
		EnvironmentName string `json:"environment_name"`
	}
	model = model.Fields("a.*,e.code AS environment_code,e.name AS environment_name")
	if err = model.Order("a.created_at DESC").Page(page, pageSize).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]agentmodel.CertificateAuthorityItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, agentmodel.CertificateAuthorityItem{
			AuditInfo: coreModel.AuditInfo{CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy,
				CreatedAt: formatDBTime(row.CreatedAt), UpdatedAt: formatDBTime(row.UpdatedAt)},
			Id: row.Id, RuntimeEnvironmentId: row.RuntimeEnvironmentId,
			EnvironmentCode: row.EnvironmentCode, EnvironmentName: row.EnvironmentName,
			Name: row.Name, CertificatePem: row.CertificatePem, Fingerprint: row.Fingerprint,
			SerialNumber: row.SerialNumber, NotBefore: formatDBTime(row.NotBefore), NotAfter: formatDBTime(row.NotAfter),
			Status: row.Status, PrivateKeyConfigured: row.PrivateKeyCiphertext != nil && strings.TrimSpace(row.PrivateKeyCiphertext.String()) != "",
		})
	}
	if err := audituser.Fill(ctx, tenantID, items, func(item *agentmodel.CertificateAuthorityItem) *coreModel.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	return &agentmodel.CertificateAuthorityListOutput{Items: items, Total: total}, nil
}

func (s *Service) CertificateAuthoritySave(ctx context.Context, input agentmodel.CertificateAuthoritySaveInput) (int64, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return 0, err
	}
	if input.RuntimeEnvironmentId <= 0 || strings.TrimSpace(input.Name) == "" || len([]rune(strings.TrimSpace(input.Name))) > 128 {
		return 0, adminInputError("CA 运行环境或名称无效")
	}
	certificate, certificatePEM, err := parseCACertificate(input.CertificatePem)
	if err != nil {
		return 0, err
	}
	var signer crypto.Signer
	if strings.TrimSpace(input.PrivateKeyPem) != "" {
		signer, err = parsePrivateKey(input.PrivateKeyPem)
		if err != nil {
			return 0, err
		}
		if !publicKeysEqual(certificate.PublicKey, signer.Public()) {
			return 0, adminInputError("CA 私钥与证书公钥不匹配")
		}
	}
	keyring, err := s.encryptionKeyring(ctx)
	if err != nil {
		return 0, err
	}
	tenantID := tenantIDFromContext(ctx)
	userID := userIDFromContext(ctx)
	status := "disabled"
	if input.Enabled {
		status = "enabled"
	}
	if input.Id == 0 {
		if signer == nil {
			return 0, adminInputError("新建 CA 时必须提供私钥")
		}
		input.Id = utility.GenID()
	}
	var encrypted *gjson.Json
	if signer != nil {
		envelope, encryptErr := agentsecret.EncryptWithKeyring(keyring, tenantID, input.Id, agentsecret.PurposeCAPrivateKey, []byte(strings.TrimSpace(input.PrivateKeyPem)))
		if encryptErr != nil {
			return 0, encryptErr
		}
		encrypted = gjson.New(envelope)
	}
	err = s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var environment entity.AgentRuntimeEnvironment
		if err := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: input.RuntimeEnvironmentId, TenantId: tenantID}).LockUpdate().Scan(&environment)); err != nil {
			return err
		}
		if environment.Id == 0 {
			return adminBusinessError("运行环境不存在")
		}
		var existing entity.AgentCertificateAuthority
		if err := normalizeOptionalScan(tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: input.Id, TenantId: tenantID}).LockUpdate().Scan(&existing)); err != nil {
			return err
		}
		if existing.Id == 0 {
			_, err := tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).Data(do.AgentCertificateAuthority{
				Id: input.Id, TenantId: tenantID, RuntimeEnvironmentId: input.RuntimeEnvironmentId,
				Name: strings.TrimSpace(input.Name), CertificatePem: certificatePEM, PrivateKeyCiphertext: encrypted,
				Fingerprint: x509Fingerprint(certificate), SerialNumber: certificate.SerialNumber.String(),
				NotBefore: gtime.New(certificate.NotBefore), NotAfter: gtime.New(certificate.NotAfter), Status: status,
				CreatedBy: userID, UpdatedBy: userID,
			}).Insert()
			return err
		}
		if existing.RuntimeEnvironmentId != input.RuntimeEnvironmentId {
			return adminBusinessError("CA 创建后不能更换运行环境")
		}
		if existing.Status == "enabled" && status == "disabled" {
			if err := ensureCertificateAuthorityCanDeactivate(txCtx, tx, tenantID, existing.Id); err != nil {
				return err
			}
		}
		certificateChanged := strings.TrimSpace(existing.CertificatePem) != certificatePEM
		if certificateChanged {
			count, err := tx.Model(dao.AgentNodeCertificate.Table()).Ctx(txCtx).
				Where(do.AgentNodeCertificate{TenantId: tenantID, CertificateAuthorityId: existing.Id, Status: "enabled"}).Count()
			if err != nil {
				return err
			}
			if count > 0 {
				return adminBusinessError("CA 仍有有效 Agent 证书，不能更换证书")
			}
			if signer == nil {
				return adminInputError("更换 CA 证书时必须同时提供匹配私钥")
			}
		}
		data := do.AgentCertificateAuthority{
			Name: strings.TrimSpace(input.Name), CertificatePem: certificatePEM,
			Fingerprint: x509Fingerprint(certificate), SerialNumber: certificate.SerialNumber.String(),
			NotBefore: gtime.New(certificate.NotBefore), NotAfter: gtime.New(certificate.NotAfter),
			Status: status, UpdatedBy: userID,
		}
		if encrypted != nil {
			data.PrivateKeyCiphertext = encrypted
		}
		_, err := tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: existing.Id, TenantId: tenantID}).Data(data).Update()
		return err
	})
	return input.Id, err
}

func (s *Service) CertificateAuthorityStatus(ctx context.Context, input agentmodel.CertificateAuthorityStatusInput) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(input.Ids)
	if err != nil {
		return err
	}
	tenantID := tenantIDFromContext(ctx)
	status := "disabled"
	if input.Enabled {
		status = "enabled"
	}
	return s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			var row entity.AgentCertificateAuthority
			if err := normalizeOptionalScan(tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
				Where(do.AgentCertificateAuthority{Id: id, TenantId: tenantID}).LockUpdate().Scan(&row)); err != nil {
				return err
			}
			if row.Id == 0 || row.Status == "revoked" {
				return adminBusinessError("CA 不存在或已撤销")
			}
			if row.Status == "enabled" && status == "disabled" {
				if err := ensureCertificateAuthorityCanDeactivate(txCtx, tx, tenantID, row.Id); err != nil {
					return err
				}
			}
			if _, err := tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
				Where(do.AgentCertificateAuthority{Id: row.Id, TenantId: tenantID}).
				Data(do.AgentCertificateAuthority{Status: status, UpdatedBy: userIDFromContext(ctx)}).Update(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) CertificateAuthorityDelete(ctx context.Context, ids []int64) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := tenantIDFromContext(ctx)
	return s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			var row entity.AgentCertificateAuthority
			if err := normalizeOptionalScan(tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
				Where(do.AgentCertificateAuthority{Id: id, TenantId: tenantID}).LockUpdate().Scan(&row)); err != nil {
				return err
			}
			if row.Id == 0 {
				return adminBusinessError("CA 不存在")
			}
			if err := ensureCertificateAuthorityCanDeactivate(txCtx, tx, tenantID, row.Id); err != nil {
				return err
			}
			userID := userIDFromContext(ctx)
			model := tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
				Where(do.AgentCertificateAuthority{Id: id, TenantId: tenantID})
			if _, err := model.Data(do.AgentCertificateAuthority{
				Status: "revoked", DeletedBy: userID, UpdatedBy: userID,
			}).Update(); err != nil {
				return err
			}
			if _, err := model.Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

func ensureCertificateAuthorityCanDeactivate(ctx context.Context, tx gdb.TX, tenantID string, authorityID int64) error {
	reference := gjson.New(map[string]string{
		certificateAuthorityIDSetting: strconv.FormatInt(authorityID, 10),
	}).MustToJsonString()
	enabledConfigurations, err := tx.Model(dao.AgentConfiguration.Table()).Ctx(ctx).
		Where(do.AgentConfiguration{TenantId: tenantID, Status: "enabled"}).
		Where("settings @> ?::jsonb", reference).
		Count()
	if err != nil {
		return err
	}
	enabledCertificates, err := tx.Model(dao.AgentNodeCertificate.Table()).Ctx(ctx).
		Where(do.AgentNodeCertificate{TenantId: tenantID, CertificateAuthorityId: authorityID, Status: "enabled"}).
		Count()
	if err != nil {
		return err
	}
	return certificateAuthorityReferenceError(enabledConfigurations, enabledCertificates)
}

func certificateAuthorityReferenceError(enabledConfigurations, enabledCertificates int) error {
	switch {
	case enabledConfigurations > 0 && enabledCertificates > 0:
		return adminBusinessError("CA 仍被启用的 Agent 配置引用且存在有效 Agent 节点证书，请先将相关配置切换到其他 CA 或停用配置，并吊销相关节点证书")
	case enabledConfigurations > 0:
		return adminBusinessError("CA 仍被启用的 Agent 配置引用，请先将相关配置切换到其他 CA 或停用配置")
	case enabledCertificates > 0:
		return adminBusinessError("CA 仍存在有效 Agent 节点证书，请先吊销相关节点证书")
	default:
		return nil
	}
}

func parseCACertificate(value string) (*x509.Certificate, string, error) {
	block, rest := pem.Decode([]byte(strings.TrimSpace(value)))
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, "", adminInputError("CA 证书必须是单个 PEM 证书")
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil || !certificate.IsCA || certificate.KeyUsage&x509.KeyUsageCertSign == 0 {
		return nil, "", adminInputError("CA 证书无效或不具备签发权限")
	}
	if !certificate.NotAfter.After(time.Now()) {
		return nil, "", adminInputError("CA 证书已过期")
	}
	canonical := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Raw}))
	return certificate, strings.TrimSpace(canonical), nil
}

func parsePrivateKey(value string) (crypto.Signer, error) {
	block, rest := pem.Decode([]byte(strings.TrimSpace(value)))
	if block == nil || len(bytes.TrimSpace(rest)) != 0 {
		return nil, adminInputError("CA 私钥必须是单个 PEM 私钥")
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if signer, ok := key.(crypto.Signer); ok {
			return signer, nil
		}
	}
	if key, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	return nil, adminInputError("CA 私钥格式无效，仅支持 PKCS#8、EC 或 RSA PEM")
}

func publicKeysEqual(left, right any) bool {
	leftDER, leftErr := x509.MarshalPKIXPublicKey(left)
	rightDER, rightErr := x509.MarshalPKIXPublicKey(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftDER, rightDER)
}

func x509Fingerprint(certificate *x509.Certificate) string {
	digest := sha256.Sum256(certificate.Raw)
	return strings.ToUpper(hex.EncodeToString(digest[:]))
}

func decodeSecretEnvelope(value *gjson.Json) (agentsecret.Envelope, error) {
	var envelope agentsecret.Envelope
	if value == nil || json.Unmarshal([]byte(value.String()), &envelope) != nil {
		return envelope, adminBusinessError("CA 私钥密文无效")
	}
	return envelope, nil
}

type issuedCertificate struct {
	CertificatePEM string
	Fingerprint    string
	SerialNumber   string
	NotBefore      time.Time
	NotAfter       time.Time
}

func issueNodeCertificateForPublicKey(ca *x509.Certificate, signer crypto.Signer, publicKey any, tenantID, environment, machineID, agentType, agentID string, validityDays int) (*issuedCertificate, error) {
	if ca == nil || signer == nil || publicKey == nil || validityDays < 1 || validityDays > maxCertificateValidityDays {
		return nil, adminInputError("Agent 证书签发参数无效")
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return nil, err
	}
	if serial.Sign() == 0 {
		serial = big.NewInt(1)
	}
	notBefore := time.Now().UTC().Add(-5 * time.Minute)
	notAfter := time.Now().UTC().Add(time.Duration(validityDays) * 24 * time.Hour)
	if ca.NotAfter.Before(notAfter) {
		notAfter = ca.NotAfter.UTC()
	}
	if !notAfter.After(notBefore) {
		return nil, adminBusinessError("CA 剩余有效期不足")
	}
	identityURI := &url.URL{Scheme: "spiffe", Host: "vogo", Path: "/tenant/" + tenantID + "/environment/" + environment + "/machine/" + machineID + "/agent/" + agentType + "/" + agentID}
	template := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: agentID},
		NotBefore: notBefore, NotAfter: notAfter,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		URIs: []*url.URL{identityURI}, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca, publicKey, signer)
	if err != nil {
		return nil, err
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	return &issuedCertificate{
		CertificatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		Fingerprint:    x509Fingerprint(certificate), SerialNumber: serial.String(), NotBefore: notBefore, NotAfter: notAfter,
	}, nil
}
