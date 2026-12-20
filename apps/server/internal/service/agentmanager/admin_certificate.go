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
	"encoding/pem"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"
	"vogo/internal/library/inputerror"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/relations"
	coreModel "vogo/internal/model"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/audituser"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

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
	if err = model.Order(listfilter.Order(ctx, "taskCA", "a.", "a.created_at DESC, a.id DESC")).Page(page, pageSize).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]agentmodel.CertificateAuthorityItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, agentmodel.CertificateAuthorityItem{
			AuditInfo: coreModel.AuditInfo{CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy,
				CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt},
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

func (s *Service) CertificateAuthorityCreate(ctx context.Context, input agentmodel.CertificateAuthorityCreateInput) (int64, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return 0, err
	}
	if input.RuntimeEnvironmentId <= 0 || strings.TrimSpace(input.Name) == "" || len([]rune(strings.TrimSpace(input.Name))) > 128 {
		return 0, adminInputError("agent.ca_environment_or_name_invalid")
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
			return 0, adminInputError("agent.ca_private_key_mismatch")
		}
	}
	tenantID := tenantIDFromContext(ctx)
	userID := userIDFromContext(ctx)
	status := "disabled"
	if input.Enabled {
		status = "enabled"
	}

	if signer == nil {
		return 0, adminInputError("agent.ca_private_key_required")
	}
	recordID := snowflake.GenID()

	var encrypted *gjson.Json
	if signer != nil {
		encrypted, err = sealCAPrivateKey(ctx, tenantID, recordID, []byte(strings.TrimSpace(input.PrivateKeyPem)))
		if err != nil {
			return 0, err
		}
	}
	err = s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var environment entity.AgentRuntimeEnvironment
		if err := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: input.RuntimeEnvironmentId, TenantId: tenantID}).LockUpdate().Scan(&environment)); err != nil {
			return err
		}
		if environment.Id == 0 {
			return adminBusinessError("agent.environment_not_found")
		}

		_, err := tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).Data(do.AgentCertificateAuthority{
			Id: recordID, TenantId: tenantID, RuntimeEnvironmentId: input.RuntimeEnvironmentId,
			Name: strings.TrimSpace(input.Name), CertificatePem: certificatePEM, PrivateKeyCiphertext: encrypted,
			Fingerprint: x509Fingerprint(certificate), SerialNumber: certificate.SerialNumber.String(),
			NotBefore: gtime.New(certificate.NotBefore), NotAfter: gtime.New(certificate.NotAfter), Status: status,
			CreatedBy: userID, UpdatedBy: userID,
		}).Insert()
		return err
	})
	return recordID, err
}

func (s *Service) CertificateAuthorityUpdate(ctx context.Context, input agentmodel.CertificateAuthorityUpdateInput) (int64, error) {
	if input.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
	if err := requireAllDataScope(ctx); err != nil {
		return 0, err
	}
	if input.RuntimeEnvironmentId <= 0 || strings.TrimSpace(input.Name) == "" || len([]rune(strings.TrimSpace(input.Name))) > 128 {
		return 0, adminInputError("agent.ca_environment_or_name_invalid")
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
			return 0, adminInputError("agent.ca_private_key_mismatch")
		}
	}
	tenantID := tenantIDFromContext(ctx)
	userID := userIDFromContext(ctx)
	status := "disabled"
	if input.Enabled {
		status = "enabled"
	}

	var encrypted *gjson.Json
	if signer != nil {
		encrypted, err = sealCAPrivateKey(ctx, tenantID, input.Id, []byte(strings.TrimSpace(input.PrivateKeyPem)))
		if err != nil {
			return 0, err
		}
	}
	err = s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var environment entity.AgentRuntimeEnvironment
		if err := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: input.RuntimeEnvironmentId, TenantId: tenantID}).LockUpdate().Scan(&environment)); err != nil {
			return err
		}
		if environment.Id == 0 {
			return adminBusinessError("agent.environment_not_found")
		}
		var existing entity.AgentCertificateAuthority
		if err := normalizeOptionalScan(tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: input.Id, TenantId: tenantID}).LockUpdate().Scan(&existing)); err != nil {
			return err
		}
		if existing.Id == 0 {
			return adminBusinessError("agent.ca_not_found")
		}

		if existing.RuntimeEnvironmentId != input.RuntimeEnvironmentId {
			return adminBusinessError("agent.ca_environment_immutable")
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
				return adminBusinessError("agent.ca_has_active_certificates")
			}
			if signer == nil {
				return adminInputError("agent.ca_replace_requires_private_key")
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
				return adminBusinessError("agent.ca_not_found_or_revoked")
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
				return adminBusinessError("agent.ca_not_found")
			}
			if err := ensureCertificateAuthorityCanDeactivate(txCtx, tx, tenantID, row.Id); err != nil {
				return err
			}
			// 已撤销的节点证书记下的签发机构是历史引用，不拦；启用中的证书上面已单独提示。
			if err := relations.ValidateDeletedDataReferences(referenceCheckContext(txCtx, tenantID), tx, "agent_certificate_authority", row.Id, true); err != nil {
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
		return adminBusinessError("agent.ca_in_use_with_node_certificates")
	case enabledConfigurations > 0:
		return adminBusinessError("agent.ca_in_use")
	case enabledCertificates > 0:
		return adminBusinessError("agent.ca_has_node_certificates")
	default:
		return nil
	}
}

func parseCACertificate(value string) (*x509.Certificate, string, error) {
	block, rest := pem.Decode([]byte(strings.TrimSpace(value)))
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, "", adminInputError("agent.ca_certificate_single_pem")
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil || !certificate.IsCA || certificate.KeyUsage&x509.KeyUsageCertSign == 0 {
		return nil, "", adminInputError("agent.ca_certificate_invalid")
	}
	if !certificate.NotAfter.After(time.Now()) {
		return nil, "", adminInputError("agent.ca_certificate_expired")
	}
	canonical := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Raw}))
	return certificate, strings.TrimSpace(canonical), nil
}

func parsePrivateKey(value string) (crypto.Signer, error) {
	block, rest := pem.Decode([]byte(strings.TrimSpace(value)))
	if block == nil || len(bytes.TrimSpace(rest)) != 0 {
		return nil, adminInputError("agent.ca_private_key_single_pem")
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
	return nil, adminInputError("agent.ca_private_key_format_invalid")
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

type issuedCertificate struct {
	CertificatePEM string
	Fingerprint    string
	SerialNumber   string
	NotBefore      time.Time
	NotAfter       time.Time
}

func issueNodeCertificateForPublicKey(ca *x509.Certificate, signer crypto.Signer, publicKey any, tenantID, environment, machineID, agentType, agentID string, validityDays int) (*issuedCertificate, error) {
	if ca == nil || signer == nil || publicKey == nil || validityDays < 1 || validityDays > maxCertificateValidityDays {
		return nil, adminInputError("agent.certificate_issue_params_invalid")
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
		return nil, adminBusinessError("agent.ca_validity_insufficient")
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
