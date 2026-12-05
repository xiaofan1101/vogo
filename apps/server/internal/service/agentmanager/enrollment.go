package agentmanager

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/agentsecret"
	"vogo/internal/service/jobcenter"
	"vogo/utility"
)

const (
	enrollmentPath         = "/api/v1/agent/enroll"
	maxEnrollmentBodyBytes = 128 * 1024
	maxCSRPEMBytes         = 64 * 1024
)

// enrollmentBodyReadTimeout 是读完接入请求体（最大 maxEnrollmentBodyBytes）的时限；测试中可调短。
var enrollmentBodyReadTimeout = 30 * time.Second

type agentEnrollmentRequest struct {
	Name     string `json:"name"`
	CSRPEM   string `json:"csrPem"`
	SourceIP string `json:"-"`
}

type agentEnrollmentResult struct {
	BearerToken         string `json:"bearerToken"`
	CertificatePEM      string `json:"certificatePem"`
	CertificateNotAfter string `json:"certificateNotAfter"`
}

type enrollmentHTTPResponse struct {
	Code    int                    `json:"code"`
	Message string                 `json:"message"`
	Data    *agentEnrollmentResult `json:"data,omitempty"`
}

func (s *Service) ConfigurationEnrollmentTicket(ctx context.Context, configurationID int64, validityMinutes int) (*agentmodel.EnrollmentTicketOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	if configurationID <= 0 {
		return nil, adminInputError("agent.configuration_id_invalid")
	}
	if validityMinutes == 0 {
		validityMinutes = defaultEnrollmentTicketMinutes
	}
	if validityMinutes < 1 || validityMinutes > maxEnrollmentTicketMinutes {
		return nil, adminInputError("agent.ticket_validity_out_of_range")
	}
	tenantID := tenantIDFromContext(ctx)
	ticketID := utility.GenID()
	expiresAt := time.Now().UTC().Add(time.Duration(validityMinutes) * time.Minute).Truncate(time.Second)
	token, tokenHash, err := issueEnrollmentTicketToken(tenantID, configurationID, ticketID, expiresAt)
	if err != nil {
		return nil, err
	}
	err = s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var configuration entity.AgentConfiguration
		if scanErr := normalizeOptionalScan(tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
			Where(do.AgentConfiguration{Id: configurationID, TenantId: tenantID, Status: "enabled"}).
			LockUpdate().Scan(&configuration)); scanErr != nil {
			return scanErr
		}
		if configuration.Id == 0 {
			return adminBusinessError("agent.configuration_unavailable")
		}
		if permissionErr := validateTrustedCredentialPermission(ctx, configuration.TrustedExecution); permissionErr != nil {
			return permissionErr
		}
		// 带票据接入的节点直接可用、能拉取配置的运行时密钥，等于预先批准：签发票据要求“批准节点”权限。
		if permissionErr := requireNodeApprovalPermission(ctx); permissionErr != nil {
			return permissionErr
		}
		var environment entity.AgentRuntimeEnvironment
		if scanErr := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: configuration.RuntimeEnvironmentId, TenantId: tenantID, Status: "enabled"}).
			Scan(&environment)); scanErr != nil {
			return scanErr
		}
		if environment.Id == 0 {
			return adminBusinessError("agent.environment_unavailable")
		}
		settings, parseErr := jsonObject(configuration.Settings)
		if parseErr != nil {
			return parseErr
		}
		_, authorityID, _, parseErr := splitEnrollmentSettings(settings)
		if parseErr != nil {
			return parseErr
		}
		if authorityID <= 0 {
			return adminBusinessError("agent.configuration_ca_missing")
		}
		var authority entity.AgentCertificateAuthority
		if scanErr := normalizeOptionalScan(tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: authorityID, TenantId: tenantID,
				RuntimeEnvironmentId: configuration.RuntimeEnvironmentId, Status: "enabled"}).
			Scan(&authority)); scanErr != nil {
			return scanErr
		}
		if authority.Id == 0 {
			return adminBusinessError("agent.client_ca_unavailable")
		}
		_, insertErr := tx.Model(dao.AgentEnrollmentTicket.Table()).Ctx(txCtx).Data(do.AgentEnrollmentTicket{
			Id: ticketID, TenantId: tenantID, RuntimeEnvironmentId: configuration.RuntimeEnvironmentId,
			ConfigurationId: configuration.Id, TokenHash: tokenHash, ExpiresAt: gtime.New(expiresAt),
			Status: "issued", CreatedBy: userIDFromContext(ctx), UpdatedBy: userIDFromContext(ctx),
		}).Insert()
		return insertErr
	})
	if err != nil {
		return nil, err
	}
	return &agentmodel.EnrollmentTicketOutput{Token: token, ExpiresAt: expiresAt.Format(time.RFC3339Nano)}, nil
}

func (s *Service) handleEnrollment(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		response.Header().Set("Allow", http.MethodPost)
		http.Error(response, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if request.Header.Get("Origin") != "" {
		writeEnrollmentError(response, publicAuthError("agent.enrollment_browser_rejected"))
		return
	}
	agentType := strings.TrimSpace(request.Header.Get("X-Agent-Type"))
	agentID := strings.TrimSpace(request.Header.Get("X-Agent-ID"))
	machineID := strings.TrimSpace(request.Header.Get("X-Agent-Machine-ID"))
	tenantID := strings.TrimSpace(request.Header.Get("X-Agent-Tenant-ID"))
	environment := strings.TrimSpace(request.Header.Get("X-Agent-Environment"))
	if request.Header.Get("X-Agent-Protocol-Version") != agentmodel.ProtocolVersion {
		writeEnrollmentError(response, publicInputError("agent.protocol_incompatible"))
		return
	}
	if agentType != agentmodel.AgentTypeTask || !safeEnvelopeIDPattern.MatchString(agentID) ||
		!safeEnvelopeIDPattern.MatchString(machineID) || !safeEnvelopeIDPattern.MatchString(environment) || tenantID == "" {
		writeEnrollmentError(response, publicInputError("agent.enrollment_identity_invalid"))
		return
	}
	bearer := parseBearerToken(request.Header.Get("Authorization"))
	sourceIP := enrollmentSourceIP(request.RemoteAddr)
	// 所有接入请求（首次接入、带票据接入、证书续期）都先按来源限流：带任意伪造凭据的请求同样要解析票据或查询节点凭证。
	if !s.enrollmentLimiter.Allow(rateLimitSource(sourceIP), time.Now()) {
		response.Header().Set("Retry-After", "60")
		g.Log().Warningf(request.Context(), "Agent 接入触发来源限流 remote=%s", safeLogValue(sourceIP))
		writeEnrollmentError(response, publicAdmissionError("agent.enrollment_too_frequent"))
		return
	}
	// 网关为长连接不设整体 ReadTimeout，接入请求体必须在时限内读完，慢速发送的请求不能长期占用连接和处理协程。
	if err := http.NewResponseController(response).SetReadDeadline(time.Now().Add(enrollmentBodyReadTimeout)); err != nil {
		g.Log().Errorf(request.Context(), "Agent 接入请求无法设置读取时限 remote=%s error=%s", safeLogValue(sourceIP), agentManagerLogDetail(err))
		writeEnrollmentError(response, publicAdmissionError("agent.enrollment_unavailable"))
		return
	}
	request.Body = http.MaxBytesReader(response, request.Body, maxEnrollmentBodyBytes)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var input agentEnrollmentRequest
	if err := decoder.Decode(&input); err != nil || ensureJSONEOF(decoder) != nil {
		writeEnrollmentError(response, publicInputError("agent.enrollment_request_invalid"))
		return
	}
	input.SourceIP = sourceIP
	data, err := s.EnrollAgent(request.Context(), bearer, tenantID, environment, machineID, agentType, agentID, input)
	if err != nil {
		g.Log().Errorf(request.Context(), "Agent 自动接入失败 tenant=%s environment=%s machine=%s type=%s agent=%s remote=%s error=%s",
			safeLogValue(tenantID), safeLogValue(environment), safeLogValue(machineID), safeLogValue(agentType),
			safeLogValue(agentID), safeLogValue(request.RemoteAddr), agentManagerLogDetail(err))
		writeEnrollmentError(response, err)
		return
	}
	writeEnrollmentJSON(response, http.StatusOK, enrollmentHTTPResponse{Code: 0, Message: "success", Data: data})
}

func (s *Service) EnrollAgent(ctx context.Context, token, tenantID, environmentCode, machineID, agentType, agentID string, input agentEnrollmentRequest) (*agentEnrollmentResult, error) {
	if agentType != agentmodel.AgentTypeTask || !safeEnvelopeIDPattern.MatchString(agentID) ||
		!safeEnvelopeIDPattern.MatchString(machineID) || !safeEnvironmentCodePattern.MatchString(environmentCode) || strings.TrimSpace(tenantID) == "" {
		return nil, publicInputError("agent.enrollment_identity_invalid")
	}
	auth, err := s.resolveEnrollmentAuth(ctx, token, tenantID, environmentCode, machineID, agentType, agentID)
	if err != nil {
		return nil, err
	}
	input.Name = strings.TrimSpace(input.Name)
	if len(input.Name) > 128 || len(input.CSRPEM) == 0 || len(input.CSRPEM) > maxCSRPEMBytes {
		return nil, publicInputError("agent.enrollment_name_or_csr_invalid")
	}
	publicKey, err := parseEnrollmentCSR(input.CSRPEM, agentID)
	if err != nil {
		return nil, err
	}
	var tenant struct {
		Status int `json:"status"`
	}
	if err = normalizeOptionalScan(dbmodel.Public(ctx, dao.Tenant).
		Fields("status").Where(do.Tenant{Id: auth.TenantID}).Scan(&tenant)); err != nil {
		return nil, err
	}
	if tenant.Status != 1 {
		return nil, publicAuthError("agent.enrollment_tenant_unavailable")
	}
	credential, err := jobcenter.GenerateCredential(jobcenter.AgentTokenPrefix)
	if err != nil {
		return nil, err
	}
	keyring, err := s.encryptionKeyring(ctx)
	if err != nil {
		return nil, err
	}
	var result *agentEnrollmentResult
	var identity agentmodel.Identity
	err = s.withTenant(ctx, auth.TenantID, func(txCtx context.Context, tx gdb.TX) error {
		var environment entity.AgentRuntimeEnvironment
		if scanErr := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{TenantId: auth.TenantID, Code: environmentCode, Status: "enabled"}).
			LockUpdate().Scan(&environment)); scanErr != nil {
			return scanErr
		}
		if environment.Id == 0 {
			return publicAuthError("agent.environment_unavailable")
		}
		var configuration entity.AgentConfiguration
		configurationQuery := tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
			Where(do.AgentConfiguration{TenantId: auth.TenantID, RuntimeEnvironmentId: environment.Id,
				AgentType: agentType, Status: "enabled"})
		if auth.ConfigurationID > 0 {
			configurationQuery = configurationQuery.Where("id", auth.ConfigurationID)
		}
		if scanErr := normalizeOptionalScan(configurationQuery.LockUpdate().Scan(&configuration)); scanErr != nil {
			return scanErr
		}
		if configuration.Id == 0 {
			return publicAuthError("agent.configuration_unavailable")
		}
		settings, parseErr := jsonObject(configuration.Settings)
		if parseErr != nil {
			return parseErr
		}
		_, authorityID, validityDays, parseErr := splitEnrollmentSettings(settings)
		if parseErr != nil {
			return parseErr
		}
		ticketAccepted := false
		var ticket entity.AgentEnrollmentTicket
		if auth.Ticket != nil {
			if scanErr := normalizeOptionalScan(tx.Model(dao.AgentEnrollmentTicket.Table()).Ctx(txCtx).
				Where(do.AgentEnrollmentTicket{Id: auth.Ticket.TicketID, TenantId: auth.TenantID,
					RuntimeEnvironmentId: environment.Id, ConfigurationId: configuration.Id}).
				LockUpdate().Scan(&ticket)); scanErr != nil {
				return scanErr
			}
			idempotent := ticket.Status == "consumed" && ticket.UsedMachineId == machineID && ticket.UsedAgentId == agentID
			if ticket.Id == 0 || (!idempotent && ticket.Status != "issued") || ticket.ExpiresAt == nil ||
				!ticket.ExpiresAt.After(gtime.Now()) || ticket.ExpiresAt.Unix() != auth.Ticket.ExpiresAt ||
				!verifyEnrollmentTicketToken(token, ticket.TokenHash) {
				return publicAuthError("agent.ticket_unusable")
			}
			ticketAccepted = true
		}
		var node entity.AgentNode
		if scanErr := normalizeOptionalScan(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{TenantId: auth.TenantID, RuntimeEnvironmentId: environment.Id,
				AgentType: agentType, AgentId: agentID}).LockUpdate().Scan(&node)); scanErr != nil {
			return scanErr
		}
		// 用过的票据只允许原节点重试接入（随后还要校验公钥一致）；原节点已删除时不能拿它新建节点。
		if ticketAccepted && ticket.Status == "consumed" && node.Id == 0 {
			return publicAuthError("agent.ticket_unusable")
		}
		if !ticketAccepted && node.Id == 0 {
			if _, lockErr := tx.ExecContext(txCtx, "SELECT pg_advisory_xact_lock(hashtext($1))", buildEnrollmentAdmissionLockKey(auth.TenantID)); lockErr != nil {
				return lockErr
			}
			limit := s.pendingEnrollmentLimit()
			var pending []struct {
				Id int64 `json:"id"`
			}
			if scanErr := tx.Raw(buildPendingEnrollmentCountSQL(), auth.TenantID, limit+1).Scan(&pending); scanErr != nil {
				return scanErr
			}
			if len(pending) >= limit {
				return publicAdmissionError("agent.pending_nodes_limit_reached")
			}
		}
		var authority entity.AgentCertificateAuthority
		if scanErr := normalizeOptionalScan(tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: authorityID, TenantId: auth.TenantID,
				RuntimeEnvironmentId: environment.Id, Status: "enabled"}).LockUpdate().Scan(&authority)); scanErr != nil {
			return scanErr
		}
		if authority.Id == 0 {
			return publicAuthError("agent.client_ca_unavailable")
		}
		caCertificate, _, parseErr := parseCACertificate(authority.CertificatePem)
		if parseErr != nil {
			return parseErr
		}
		envelope, parseErr := decodeSecretEnvelope(authority.PrivateKeyCiphertext)
		if parseErr != nil {
			return parseErr
		}
		plain, needsRotation, decryptErr := agentsecret.DecryptWithKeyring(keyring, auth.TenantID, authority.Id, agentsecret.PurposeCAPrivateKey, envelope)
		if decryptErr != nil {
			return fmt.Errorf("decrypt Agent enrollment CA private key: %w", decryptErr)
		}
		if needsRotation {
			rotated, encryptErr := agentsecret.EncryptWithKeyring(keyring, auth.TenantID, authority.Id, agentsecret.PurposeCAPrivateKey, plain)
			if encryptErr != nil {
				return fmt.Errorf("rotate Agent enrollment CA private key: %w", encryptErr)
			}
			if _, updateErr := tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
				Where(do.AgentCertificateAuthority{Id: authority.Id, TenantId: auth.TenantID}).
				Data(do.AgentCertificateAuthority{PrivateKeyCiphertext: gjson.New(rotated)}).Update(); updateErr != nil {
				return updateErr
			}
		}
		caSigner, parseErr := parsePrivateKey(string(plain))
		if parseErr != nil {
			return parseErr
		}
		issued, issueErr := issueNodeCertificateForPublicKey(caCertificate, caSigner, publicKey,
			auth.TenantID, environment.Code, machineID, agentType, agentID, validityDays)
		if issueErr != nil {
			return issueErr
		}

		now := gtime.Now()
		if node.Id == 0 {
			node.Id = utility.GenID()
			name := input.Name
			if name == "" {
				name = agentID
			}
			if _, insertErr := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).Data(do.AgentNode{
				Id: node.Id, TenantId: auth.TenantID, RuntimeEnvironmentId: environment.Id,
				MachineId: machineID, AgentType: agentType, AgentId: agentID, Name: name,
				Ip:      input.SourceIP,
				TokenId: credential.TokenID, SecretHash: credential.SecretHash,
				Labels: emptyJSONObject(), Capabilities: emptyJSONArray(), TotalSlots: 1, AvailableSlots: 0,
				Status: func() string { status, _ := initialEnrollmentStatus(ticketAccepted); return status }(), CredentialExpiresAt: gtime.New(issued.NotAfter),
				CertificateFingerprint: issued.Fingerprint,
			}).Insert(); insertErr != nil {
				return insertErr
			}
		} else {
			if node.Status == "disabled" || node.Status == "revoked" {
				return publicAuthError("agent.node_disabled_or_revoked")
			}
			if node.MachineId != machineID {
				return publicAuthError("agent.agent_id_bound_elsewhere")
			}
			if auth.NodeID > 0 && auth.NodeID != node.Id {
				return publicAuthError("agent.node_credential_mismatch")
			}
			if matchErr := ensureEnrollmentPublicKeyMatches(txCtx, tx, auth.TenantID, node.Id, publicKey); matchErr != nil {
				return matchErr
			}
			if _, deleteErr := dbmodel.PublicTX(txCtx, tx, dao.AgentIdentityLocator).
				Where(do.AgentIdentityLocator{TokenId: node.TokenId, TenantId: auth.TenantID}).Delete(); deleteErr != nil {
				return deleteErr
			}
			name := node.Name
			if input.Name != "" {
				name = input.Name
			}
			nextStatus := reEnrolledNodeStatus(node.Status, ticketAccepted)
			update := do.AgentNode{
				Name: name, TokenId: credential.TokenID, SecretHash: credential.SecretHash,
				CredentialExpiresAt: gtime.New(issued.NotAfter), CertificateFingerprint: issued.Fingerprint,
				Status: nextStatus, AvailableSlots: 0,
			}
			if input.SourceIP != "" {
				update.Ip = input.SourceIP
			}
			if _, updateErr := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
				Where(do.AgentNode{Id: node.Id, TenantId: auth.TenantID}).Data(update).Update(); updateErr != nil {
				return updateErr
			}
		}
		if _, revokeErr := tx.Model(dao.AgentNodeCertificate.Table()).Ctx(txCtx).
			Where(do.AgentNodeCertificate{TenantId: auth.TenantID, NodeId: node.Id, Status: "enabled"}).
			Data(do.AgentNodeCertificate{Status: "revoked", RevokedAt: now}).Update(); revokeErr != nil {
			return revokeErr
		}
		certificateID := utility.GenID()
		if _, insertErr := tx.Model(dao.AgentNodeCertificate.Table()).Ctx(txCtx).Data(do.AgentNodeCertificate{
			Id: certificateID, TenantId: auth.TenantID, RuntimeEnvironmentId: environment.Id,
			NodeId: node.Id, CertificateAuthorityId: authority.Id, CertificatePem: issued.CertificatePEM,
			Fingerprint: issued.Fingerprint, SerialNumber: issued.SerialNumber,
			NotBefore: gtime.New(issued.NotBefore), NotAfter: gtime.New(issued.NotAfter), Status: "enabled",
		}).Insert(); insertErr != nil {
			return insertErr
		}
		nodeStatus := node.Status
		if nodeStatus == "" {
			nodeStatus, _ = initialEnrollmentStatus(ticketAccepted)
		} else {
			nodeStatus = reEnrolledNodeStatus(nodeStatus, ticketAccepted)
		}
		locatorStatus := "active"
		if nodeStatus == "pending" {
			locatorStatus = "disabled"
		}
		if _, insertErr := dbmodel.PublicTX(txCtx, tx, dao.AgentIdentityLocator).
			Data(do.AgentIdentityLocator{
				TokenId: credential.TokenID, TenantId: auth.TenantID, RuntimeEnvironmentId: environment.Id,
				NodeId: node.Id, AgentType: agentType, Status: locatorStatus,
			}).Insert(); insertErr != nil {
			return insertErr
		}
		if ticketAccepted && ticket.Status == "issued" {
			if _, updateErr := tx.Model(dao.AgentEnrollmentTicket.Table()).Ctx(txCtx).
				Where(do.AgentEnrollmentTicket{Id: ticket.Id, TenantId: auth.TenantID, Status: "issued"}).
				Data(do.AgentEnrollmentTicket{Status: "consumed", UsedAt: now, UsedMachineId: machineID,
					UsedAgentId: agentID, UpdatedBy: userIDFromContext(ctx)}).Update(); updateErr != nil {
				return updateErr
			}
		}
		identity = agentmodel.Identity{TenantId: auth.TenantID, RuntimeEnvironmentId: environment.Id,
			EnvironmentCode: environment.Code, MachineId: machineID, AgentType: agentType, AgentId: agentID}
		result = &agentEnrollmentResult{BearerToken: credential.Token, CertificatePEM: issued.CertificatePEM,
			CertificateNotAfter: issued.NotAfter.UTC().Format(time.RFC3339Nano)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.registry.Disconnect(identity.TenantId, identity.RuntimeEnvironmentId, identity.AgentType, identity.AgentId)
	return result, nil
}

func (s *Service) pendingEnrollmentLimit() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.config.PendingLimit > 0 {
		return s.config.PendingLimit
	}
	return defaultPendingLimit
}

type enrollmentAuth struct {
	TenantID        string
	ConfigurationID int64
	NodeID          int64
	Ticket          *enrollmentTicketClaims
}

func (s *Service) resolveEnrollmentAuth(ctx context.Context, token, tenantID, environmentCode, machineID, agentType, agentID string) (enrollmentAuth, error) {
	result := enrollmentAuth{TenantID: strings.TrimSpace(tenantID)}
	token = strings.TrimSpace(token)
	if token == "" {
		return result, nil
	}
	if strings.HasPrefix(token, enrollmentTicketPrefix) {
		claims, err := parseEnrollmentTicketToken(token)
		if err != nil {
			return enrollmentAuth{}, err
		}
		if claims.TenantID != result.TenantID {
			return enrollmentAuth{}, publicAuthError("agent.ticket_tenant_mismatch")
		}
		result.ConfigurationID = claims.ConfigurationID
		result.Ticket = &claims
		return result, nil
	}
	identity, err := jobcenter.JobCenter().AuthenticateAgent(ctx, token)
	if err != nil {
		return enrollmentAuth{}, err
	}
	if identity.TenantId != result.TenantID || identity.EnvironmentCode != environmentCode ||
		identity.MachineId != machineID || identity.AgentId != agentID || agentType != agentmodel.AgentTypeTask {
		return enrollmentAuth{}, publicAuthError("agent.node_credential_mismatch")
	}
	result.NodeID = identity.AgentRecordId
	return result, nil
}

func initialEnrollmentStatus(ticketAccepted bool) (string, string) {
	if ticketAccepted {
		return "offline", "active"
	}
	return "pending", "disabled"
}

func parseEnrollmentCSR(value, agentID string) (*ecdsa.PublicKey, error) {
	block, rest := pem.Decode([]byte(strings.TrimSpace(value)))
	if block == nil || block.Type != "CERTIFICATE REQUEST" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, publicInputError("agent.csr_single_pem")
	}
	request, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil || request.CheckSignature() != nil || strings.TrimSpace(request.Subject.CommonName) != agentID {
		return nil, publicInputError("agent.csr_invalid")
	}
	publicKey, ok := request.PublicKey.(*ecdsa.PublicKey)
	if !ok || publicKey.Curve != elliptic.P256() {
		return nil, publicInputError("agent.csr_key_unsupported")
	}
	return publicKey, nil
}

func ensureEnrollmentPublicKeyMatches(ctx context.Context, tx gdb.TX, tenantID string, nodeID int64, publicKey *ecdsa.PublicKey) error {
	var certificate entity.AgentNodeCertificate
	if err := normalizeOptionalScan(tx.Model(dao.AgentNodeCertificate.Table()).Ctx(ctx).
		Where(do.AgentNodeCertificate{TenantId: tenantID, NodeId: nodeID, Status: "enabled"}).
		Order("created_at DESC").Scan(&certificate)); err != nil {
		return err
	}
	if certificate.Id == 0 {
		return publicAuthError("agent.node_certificate_state_invalid")
	}
	existing, err := parseSingleCertificate(certificate.CertificatePem)
	if err != nil || !publicKeysEqual(existing.PublicKey, publicKey) {
		return publicAuthError("agent.agent_id_key_mismatch")
	}
	return nil
}

func parseSingleCertificate(value string) (*x509.Certificate, error) {
	block, rest := pem.Decode([]byte(strings.TrimSpace(value)))
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, fmt.Errorf("invalid Agent certificate PEM")
	}
	return x509.ParseCertificate(block.Bytes)
}

func writeEnrollmentError(response http.ResponseWriter, err error) {
	wire := safeWireError(err)
	status := http.StatusInternalServerError
	switch wire.Code {
	case consts.CodeInvalidToken, consts.CodeTokenExpired, consts.CodeNotLoggedIn:
		status = http.StatusUnauthorized
	case consts.CodeNoPermission:
		status = http.StatusForbidden
	case consts.CodeParamInvalid, consts.CodeParamMissing, gcode.CodeValidationFailed.Code():
		status = http.StatusBadRequest
	case gcode.CodeServerBusy.Code():
		status = http.StatusTooManyRequests
	}
	writeEnrollmentJSON(response, status, enrollmentHTTPResponse{Code: wire.Code, Message: wire.Message})
}

func writeEnrollmentJSON(response http.ResponseWriter, status int, value enrollmentHTTPResponse) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.Header().Set("Cache-Control", "no-store")
	response.WriteHeader(status)
	if err := json.NewEncoder(response).Encode(value); err != nil {
		g.Log().Errorf(context.Background(), "Agent 自动接入响应编码失败 error=%s", agentManagerLogDetail(err))
	}
}

// reEnrolledNodeStatus 是已有节点重新接入（含证书续期）后的状态：带票据的待审核节点转为离线；
// 管理员设置的排空保持不变，否则节点重新接入就能撤销排空；其余状态回到离线，由心跳恢复在线。
func reEnrolledNodeStatus(current string, ticketAccepted bool) string {
	switch current {
	case "pending":
		if ticketAccepted {
			return "offline"
		}
		return "pending"
	case "draining":
		return "draining"
	default:
		return "offline"
	}
}
