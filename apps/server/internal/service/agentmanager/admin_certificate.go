package agentmanager

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/url"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/agentsecret"
	"vogo/utility"
)

func (s *Service) encryptionKey(ctx context.Context) ([]byte, error) {
	s.secretMu.Lock()
	defer s.secretMu.Unlock()
	if len(s.secretKey) > 0 {
		return append([]byte(nil), s.secretKey...), nil
	}
	key, err := agentsecret.ResolveKey(ctx)
	if err != nil {
		return nil, err
	}
	s.secretKey = append([]byte(nil), key...)
	return append([]byte(nil), key...), nil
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
			Id: row.Id, RuntimeEnvironmentId: row.RuntimeEnvironmentId,
			EnvironmentCode: row.EnvironmentCode, EnvironmentName: row.EnvironmentName,
			Name: row.Name, CertificatePem: row.CertificatePem, Fingerprint: row.Fingerprint,
			SerialNumber: row.SerialNumber, NotBefore: formatDBTime(row.NotBefore), NotAfter: formatDBTime(row.NotAfter),
			Status: row.Status, PrivateKeyConfigured: row.PrivateKeyCiphertext != nil && strings.TrimSpace(row.PrivateKeyCiphertext.String()) != "",
			UpdatedAt: formatDBTime(row.UpdatedAt),
		})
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
	key, err := s.encryptionKey(ctx)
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
		envelope, encryptErr := agentsecret.Encrypt(key, tenantID, input.Id, agentsecret.PurposeCAPrivateKey, []byte(strings.TrimSpace(input.PrivateKeyPem)))
		if encryptErr != nil {
			return 0, encryptErr
		}
		encrypted = gjson.New(envelope)
	}
	err = s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var environment entity.AgentRuntimeEnvironment
		if err := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: input.RuntimeEnvironmentId, TenantId: tenantID}).Where("deleted_at IS NULL").LockUpdate().Scan(&environment)); err != nil {
			return err
		}
		if environment.Id == 0 {
			return adminBusinessError("运行环境不存在")
		}
		var existing entity.AgentCertificateAuthority
		if err := normalizeOptionalScan(tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: input.Id, TenantId: tenantID}).Where("deleted_at IS NULL").LockUpdate().Scan(&existing)); err != nil {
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
		certificateChanged := strings.TrimSpace(existing.CertificatePem) != certificatePEM
		if certificateChanged {
			count, err := tx.Model(dao.AgentNodeCertificate.Table()).Ctx(txCtx).
				Where(do.AgentNodeCertificate{TenantId: tenantID, CertificateAuthorityId: existing.Id, Status: "enabled"}).
				Where("deleted_at IS NULL").Count()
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
	if err := ensurePositiveID(input.Id, "CA ID"); err != nil {
		return err
	}
	tenantID := tenantIDFromContext(ctx)
	status := "disabled"
	if input.Enabled {
		status = "enabled"
	}
	return s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var row entity.AgentCertificateAuthority
		if err := normalizeOptionalScan(tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: input.Id, TenantId: tenantID}).Where("deleted_at IS NULL").LockUpdate().Scan(&row)); err != nil {
			return err
		}
		if row.Id == 0 || row.Status == "revoked" {
			return adminBusinessError("CA 不存在或已撤销")
		}
		_, err := tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: row.Id, TenantId: tenantID}).
			Data(do.AgentCertificateAuthority{Status: status, UpdatedBy: userIDFromContext(ctx)}).Update()
		return err
	})
}

func (s *Service) CertificateAuthorityDelete(ctx context.Context, id int64) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	if err := ensurePositiveID(id, "CA ID"); err != nil {
		return err
	}
	tenantID := tenantIDFromContext(ctx)
	return s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var row entity.AgentCertificateAuthority
		if err := normalizeOptionalScan(tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: id, TenantId: tenantID}).Where("deleted_at IS NULL").LockUpdate().Scan(&row)); err != nil {
			return err
		}
		if row.Id == 0 {
			return adminBusinessError("CA 不存在")
		}
		count, err := tx.Model(dao.AgentNodeCertificate.Table()).Ctx(txCtx).
			Where(do.AgentNodeCertificate{TenantId: tenantID, CertificateAuthorityId: id, Status: "enabled"}).
			Where("deleted_at IS NULL").Count()
		if err != nil {
			return err
		}
		if count > 0 {
			return adminBusinessError("CA 仍有有效 Agent 证书，请先吊销")
		}
		now := gtime.Now()
		_, err = tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: id, TenantId: tenantID}).Data(do.AgentCertificateAuthority{
			Status: "revoked", DeletedAt: now, DeletedBy: userIDFromContext(ctx), UpdatedBy: userIDFromContext(ctx),
		}).Update()
		return err
	})
}

func (s *Service) NodeCertificateIssue(ctx context.Context, input agentmodel.NodeCertificateIssueInput) (*agentmodel.NodeCertificateIssueOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	if input.NodeId <= 0 || input.CertificateAuthorityId <= 0 || input.ValidityDays < 1 || input.ValidityDays > 825 {
		return nil, adminInputError("Agent 证书签发参数无效")
	}
	key, err := s.encryptionKey(ctx)
	if err != nil {
		return nil, err
	}
	tenantID := tenantIDFromContext(ctx)
	userID := userIDFromContext(ctx)
	var output *agentmodel.NodeCertificateIssueOutput
	err = s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var node entity.AgentNode
		if err := normalizeOptionalScan(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: input.NodeId, TenantId: tenantID}).Where("deleted_at IS NULL").LockUpdate().Scan(&node)); err != nil {
			return err
		}
		if node.Id == 0 || node.Status == "revoked" {
			return adminBusinessError("Agent 节点不存在或已撤销")
		}
		var environment entity.AgentRuntimeEnvironment
		if err := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: node.RuntimeEnvironmentId, TenantId: tenantID, Status: "enabled"}).
			Where("deleted_at IS NULL").Scan(&environment)); err != nil {
			return err
		}
		if environment.Id == 0 {
			return adminBusinessError("运行环境不存在或未启用")
		}
		var authority entity.AgentCertificateAuthority
		if err := normalizeOptionalScan(tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: input.CertificateAuthorityId, TenantId: tenantID,
				RuntimeEnvironmentId: node.RuntimeEnvironmentId, Status: "enabled"}).
			Where("deleted_at IS NULL").LockUpdate().Scan(&authority)); err != nil {
			return err
		}
		if authority.Id == 0 {
			return adminBusinessError("CA 不存在、未启用或不属于该运行环境")
		}
		caCertificate, _, err := parseCACertificate(authority.CertificatePem)
		if err != nil {
			return err
		}
		envelope, err := decodeSecretEnvelope(authority.PrivateKeyCiphertext)
		if err != nil {
			return err
		}
		plain, err := agentsecret.Decrypt(key, tenantID, authority.Id, agentsecret.PurposeCAPrivateKey, envelope)
		if err != nil {
			return err
		}
		caSigner, err := parsePrivateKey(string(plain))
		if err != nil {
			return err
		}
		issued, err := issueNodeCertificate(caCertificate, caSigner, tenantID, environment.Code, node.AgentType, node.AgentId, input.ValidityDays)
		if err != nil {
			return err
		}
		now := gtime.Now()
		if _, err = tx.Model(dao.AgentNodeCertificate.Table()).Ctx(txCtx).
			Where(do.AgentNodeCertificate{TenantId: tenantID, NodeId: node.Id, Status: "enabled"}).Where("deleted_at IS NULL").
			Data(do.AgentNodeCertificate{Status: "revoked", RevokedAt: now, UpdatedBy: userID}).Update(); err != nil {
			return err
		}
		certificateID := utility.GenID()
		if _, err = tx.Model(dao.AgentNodeCertificate.Table()).Ctx(txCtx).Data(do.AgentNodeCertificate{
			Id: certificateID, TenantId: tenantID, RuntimeEnvironmentId: node.RuntimeEnvironmentId,
			NodeId: node.Id, CertificateAuthorityId: authority.Id, CertificatePem: issued.CertificatePEM,
			Fingerprint: issued.Fingerprint, SerialNumber: issued.SerialNumber,
			NotBefore: gtime.New(issued.NotBefore), NotAfter: gtime.New(issued.NotAfter), Status: "enabled",
			CreatedBy: userID, UpdatedBy: userID,
		}).Insert(); err != nil {
			return err
		}
		if _, err = tx.Model(dao.AgentNode.Table()).Ctx(txCtx).Where(do.AgentNode{Id: node.Id, TenantId: tenantID}).
			Data(do.AgentNode{CertificateFingerprint: issued.Fingerprint, UpdatedBy: userID}).Update(); err != nil {
			return err
		}
		output = &agentmodel.NodeCertificateIssueOutput{
			CertificateId: certificateID, CertificatePem: issued.CertificatePEM, PrivateKeyPem: issued.PrivateKeyPEM,
			Fingerprint: issued.Fingerprint, SerialNumber: issued.SerialNumber,
			NotAfter: issued.NotAfter.UTC().Format(time.RFC3339Nano),
		}
		return nil
	})
	return output, err
}

func (s *Service) NodeCertificateRevoke(ctx context.Context, input agentmodel.NodeCertificateRevokeInput) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	if err := ensurePositiveID(input.CertificateId, "Agent 证书 ID"); err != nil {
		return err
	}
	tenantID := tenantIDFromContext(ctx)
	var identity agentmodel.Identity
	err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var certificate entity.AgentNodeCertificate
		if err := normalizeOptionalScan(tx.Model(dao.AgentNodeCertificate.Table()).Ctx(txCtx).
			Where(do.AgentNodeCertificate{Id: input.CertificateId, TenantId: tenantID}).Where("deleted_at IS NULL").LockUpdate().Scan(&certificate)); err != nil {
			return err
		}
		if certificate.Id == 0 || certificate.Status != "enabled" {
			return adminBusinessError("Agent 证书不存在或已吊销")
		}
		var node entity.AgentNode
		if err := normalizeOptionalScan(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: certificate.NodeId, TenantId: tenantID}).Where("deleted_at IS NULL").LockUpdate().Scan(&node)); err != nil {
			return err
		}
		now := gtime.Now()
		if _, err := tx.Model(dao.AgentNodeCertificate.Table()).Ctx(txCtx).
			Where(do.AgentNodeCertificate{Id: certificate.Id, TenantId: tenantID}).
			Data(do.AgentNodeCertificate{Status: "revoked", RevokedAt: now, UpdatedBy: userIDFromContext(ctx)}).Update(); err != nil {
			return err
		}
		if node.Id > 0 && node.CertificateFingerprint == certificate.Fingerprint {
			if _, err := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).Where(do.AgentNode{Id: node.Id, TenantId: tenantID}).
				Data(do.AgentNode{CertificateFingerprint: "", Status: "offline", AvailableSlots: 0, UpdatedBy: userIDFromContext(ctx)}).Update(); err != nil {
				return err
			}
			identity = agentmodel.Identity{TenantId: tenantID, RuntimeEnvironmentId: node.RuntimeEnvironmentId, AgentType: node.AgentType, AgentId: node.AgentId}
		}
		return nil
	})
	if err == nil && identity.AgentId != "" {
		s.registry.Disconnect(identity.TenantId, identity.RuntimeEnvironmentId, identity.AgentType, identity.AgentId)
	}
	return err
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
	PrivateKeyPEM  string
	Fingerprint    string
	SerialNumber   string
	NotBefore      time.Time
	NotAfter       time.Time
}

func issueNodeCertificate(ca *x509.Certificate, signer crypto.Signer, tenantID, environment, agentType, agentID string, validityDays int) (*issuedCertificate, error) {
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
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
	identityURI := &url.URL{Scheme: "spiffe", Host: "vogo", Path: "/tenant/" + tenantID + "/environment/" + environment + "/agent/" + agentType + "/" + agentID}
	template := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: agentID},
		NotBefore: notBefore, NotAfter: notAfter,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		URIs: []*url.URL{identityURI}, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca, &privateKey.PublicKey, signer)
	if err != nil {
		return nil, err
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	privateDER, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return nil, err
	}
	return &issuedCertificate{
		CertificatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		PrivateKeyPEM:  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER})),
		Fingerprint:    x509Fingerprint(certificate), SerialNumber: serial.String(), NotBefore: notBefore, NotAfter: notAfter,
	}, nil
}

var _ crypto.Signer = (*rsa.PrivateKey)(nil)
