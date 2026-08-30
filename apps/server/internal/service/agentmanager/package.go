package agentmanager

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	agentbundle "vogo-agent-bundle"
	"vogo/internal/dao"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/agentsecret"
)

const maxAgentTemplateBytes = 512 * 1024 * 1024

const agentPackageTicketCompensationTimeout = 5 * time.Second

const (
	packageReasonConfigurationNotFound            = "configuration_not_found"
	packageReasonConfigurationDisabled            = "configuration_disabled"
	packageReasonEnvironmentUnavailable           = "environment_unavailable"
	packageReasonCertificateAuthorityMissing      = "certificate_authority_missing"
	packageReasonCertificateAuthorityUnavailable  = "certificate_authority_unavailable"
	packageReasonCertificatePrivateKeyUnavailable = "certificate_private_key_unavailable"
	packageReasonTemplateMissing                  = "template_missing"
	packageReasonTemplateInvalid                  = "template_invalid"
	packageReasonNoAvailableTarget                = "no_available_target"
)

var agentPackageTargets = [][2]string{
	{"linux", "amd64"}, {"linux", "arm64"},
	{"windows", "amd64"}, {"windows", "arm64"},
	{"darwin", "amd64"}, {"darwin", "arm64"},
}

type agentPackageReadinessState struct {
	ConfigurationExists  bool
	ConfigurationEnabled bool
	EnvironmentEnabled   bool
	AuthorityConfigured  bool
	AuthorityAvailable   bool
	PrivateKeyAvailable  bool
}

type agentPackageInput struct {
	TenantID        string
	Environment     string
	AgentType       string
	OS              string
	Arch            string
	EnrollmentToken string
}

func (s *Service) ConfigurationPackage(ctx context.Context, input agentmodel.ConfigurationPackageInput) (*agentmodel.ConfigurationPackageOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	if input.ConfigurationId <= 0 {
		return nil, adminInputError("Agent 配置 ID 无效")
	}
	templateName, err := agentTemplateFileName(agentmodel.AgentTypeTask, input.OS, input.Arch)
	if err != nil {
		return nil, err
	}
	tenantID := tenantIDFromContext(ctx)
	var configuration struct {
		entity.AgentConfiguration
		EnvironmentCode string `json:"environment_code"`
	}
	err = s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		return normalizeOptionalScan(tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).As("c").
			Fields("c.*,e.code AS environment_code").
			LeftJoin(dao.AgentRuntimeEnvironment.Table()+" e", "e.tenant_id=c.tenant_id AND e.id=c.runtime_environment_id AND e.deleted_at IS NULL").
			Where(do.AgentConfiguration{Id: input.ConfigurationId, TenantId: tenantID, Status: "enabled"}).
			Where("c.deleted_at IS NULL").Where("e.status", "enabled").Scan(&configuration))
	})
	if err != nil {
		return nil, err
	}
	if configuration.Id == 0 || configuration.AgentType != agentmodel.AgentTypeTask || strings.TrimSpace(configuration.EnvironmentCode) == "" {
		return nil, adminBusinessError("Agent 配置或运行环境不存在、未启用")
	}
	readiness, err := s.ConfigurationPackageReadiness(ctx, configuration.Id)
	if err != nil {
		return nil, err
	}
	if !readiness.Ready {
		return nil, packageReadinessError(readiness.Reasons)
	}
	var selected *agentmodel.PackageTarget
	for index := range readiness.Targets {
		if readiness.Targets[index].OS == input.OS && readiness.Targets[index].Arch == input.Arch {
			selected = &readiness.Targets[index]
			break
		}
	}
	if selected == nil || !selected.Available {
		return nil, adminBusinessError(fmt.Sprintf("%s/%s 的 Agent 模板尚未部署或不可用，请先构建并上传该目标模板", input.OS, input.Arch))
	}
	template, err := readAgentTemplate(ctx, templateName)
	if err != nil {
		g.Log().Errorf(ctx, "读取 Agent 下载模板失败 target=%s/%s error=%s", input.OS, input.Arch, agentManagerLogDetail(err))
		return nil, adminBusinessError(fmt.Sprintf("%s/%s 的 Agent 模板读取失败，请检查服务端模板目录、文件权限和模板完整性", input.OS, input.Arch))
	}

	packageInput := agentPackageInput{
		TenantID: tenantID, Environment: configuration.EnvironmentCode, AgentType: configuration.AgentType,
		OS: input.OS, Arch: input.Arch,
	}
	return buildConfigurationPackage(
		template,
		packageInput,
		strings.TrimSpace(input.Activation),
		readiness.Version,
		func() (*agentmodel.EnrollmentTicketOutput, error) {
			return s.ConfigurationEnrollmentTicket(ctx, configuration.Id, input.ValidityMinutes)
		},
		func(token string) error {
			compensationCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), agentPackageTicketCompensationTimeout)
			defer cancel()
			return s.revokeIssuedEnrollmentTicket(compensationCtx, tenantID, token)
		},
	)
}

func (s *Service) ConfigurationPackageReadiness(ctx context.Context, configurationID int64) (*agentmodel.ConfigurationPackageReadinessOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	if configurationID <= 0 {
		return nil, adminInputError("Agent 配置 ID 无效")
	}
	state, err := s.loadAgentPackageReadinessState(ctx, tenantIDFromContext(ctx), configurationID)
	if err != nil {
		g.Log().Errorf(ctx, "检查 Agent 安装包就绪状态失败 configuration=%d error=%s", configurationID, agentManagerLogDetail(err))
		return nil, err
	}
	return buildAgentPackageReadiness(ctx, state, agentPackageVersion(ctx)), nil
}

func (s *Service) loadAgentPackageReadinessState(ctx context.Context, tenantID string, configurationID int64) (agentPackageReadinessState, error) {
	state := agentPackageReadinessState{}
	keyring, err := s.encryptionKeyring(ctx)
	if err != nil {
		return state, err
	}
	var authority entity.AgentCertificateAuthority
	err = s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var configuration entity.AgentConfiguration
		if scanErr := normalizeOptionalScan(tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
			Where(do.AgentConfiguration{Id: configurationID, TenantId: tenantID}).Scan(&configuration)); scanErr != nil {
			return scanErr
		}
		if configuration.Id == 0 || configuration.AgentType != agentmodel.AgentTypeTask {
			return nil
		}
		state.ConfigurationExists = true
		state.ConfigurationEnabled = configuration.Status == "enabled"

		var environment entity.AgentRuntimeEnvironment
		if scanErr := normalizeOptionalScan(tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(txCtx).
			Where(do.AgentRuntimeEnvironment{Id: configuration.RuntimeEnvironmentId, TenantId: tenantID}).Scan(&environment)); scanErr != nil {
			return scanErr
		}
		state.EnvironmentEnabled = environment.Id > 0 && environment.Status == "enabled"

		settings, parseErr := jsonObject(configuration.Settings)
		if parseErr != nil {
			g.Log().Errorf(txCtx, "解析 Agent 安装包配置失败 configuration=%d error=%s", configurationID, agentManagerLogDetail(parseErr))
			return nil
		}
		_, authorityID, _, parseErr := splitEnrollmentSettings(settings)
		if parseErr != nil {
			g.Log().Errorf(txCtx, "解析 Agent 证书配置失败 configuration=%d error=%s", configurationID, agentManagerLogDetail(parseErr))
			return nil
		}
		state.AuthorityConfigured = authorityID > 0
		if authorityID <= 0 {
			return nil
		}
		if scanErr := normalizeOptionalScan(tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: authorityID, TenantId: tenantID,
				RuntimeEnvironmentId: configuration.RuntimeEnvironmentId}).Scan(&authority)); scanErr != nil {
			return scanErr
		}
		return nil
	})
	if err != nil || !state.AuthorityConfigured {
		return state, err
	}
	return s.validateAgentPackageAuthority(ctx, tenantID, configurationID, keyring, state, authority)
}

func (s *Service) validateAgentPackageAuthority(
	ctx context.Context,
	tenantID string,
	configurationID int64,
	keyring agentsecret.Keyring,
	state agentPackageReadinessState,
	authority entity.AgentCertificateAuthority,
) (agentPackageReadinessState, error) {
	if authority.Id == 0 || authority.Status != "enabled" || authority.NotBefore == nil || authority.NotAfter == nil ||
		authority.NotBefore.After(gtime.Now()) || !authority.NotAfter.After(gtime.Now()) {
		return state, nil
	}
	certificate, _, parseErr := parseCACertificate(authority.CertificatePem)
	if parseErr != nil {
		g.Log().Errorf(ctx, "解析 Agent CA 证书失败 configuration=%d authority=%d error=%s", configurationID, authority.Id, agentManagerLogDetail(parseErr))
		return state, nil
	}
	state.AuthorityAvailable = true
	if authority.PrivateKeyCiphertext == nil || strings.TrimSpace(authority.PrivateKeyCiphertext.String()) == "" {
		return state, nil
	}
	envelope, parseErr := decodeSecretEnvelope(authority.PrivateKeyCiphertext)
	if parseErr != nil {
		g.Log().Errorf(ctx, "解析 Agent CA 私钥密文失败 configuration=%d authority=%d error=%s", configurationID, authority.Id, agentManagerLogDetail(parseErr))
		return state, nil
	}
	plaintext, needsRotation, decryptErr := agentsecret.DecryptWithKeyring(keyring, tenantID, authority.Id, agentsecret.PurposeCAPrivateKey, envelope)
	if decryptErr != nil {
		g.Log().Errorf(ctx, "解密 Agent CA 私钥失败 configuration=%d authority=%d error=%s", configurationID, authority.Id, agentManagerLogDetail(decryptErr))
		return state, nil
	}
	defer clear(plaintext)
	if needsRotation {
		rotated, encryptErr := agentsecret.EncryptWithKeyring(keyring, tenantID, authority.Id, agentsecret.PurposeCAPrivateKey, plaintext)
		if encryptErr != nil {
			return state, encryptErr
		}
		if err := s.rotateAgentPackageAuthorityKey(ctx, tenantID, authority.Id, rotated); err != nil {
			return state, err
		}
	}
	signer, parseErr := parsePrivateKey(string(plaintext))
	if parseErr != nil || !publicKeysEqual(certificate.PublicKey, signer.Public()) {
		if parseErr == nil {
			parseErr = fmt.Errorf("Agent CA private key does not match certificate")
		}
		g.Log().Errorf(ctx, "校验 Agent CA 私钥失败 configuration=%d authority=%d error=%s", configurationID, authority.Id, agentManagerLogDetail(parseErr))
		return state, nil
	}
	state.PrivateKeyAvailable = true
	return state, nil
}

func (s *Service) rotateAgentPackageAuthorityKey(ctx context.Context, tenantID string, authorityID int64, rotated agentsecret.Envelope) error {
	return s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		_, err := tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: authorityID, TenantId: tenantID}).
			Data(do.AgentCertificateAuthority{PrivateKeyCiphertext: gjson.New(rotated)}).Update()
		return err
	})
}

func buildAgentPackageReadiness(ctx context.Context, state agentPackageReadinessState, version string) *agentmodel.ConfigurationPackageReadinessOutput {
	result := &agentmodel.ConfigurationPackageReadinessOutput{Reasons: make([]string, 0), Version: strings.TrimSpace(version), Targets: make([]agentmodel.PackageTarget, 0, len(agentPackageTargets))}
	if !state.ConfigurationExists {
		result.Reasons = append(result.Reasons, packageReasonConfigurationNotFound)
	} else if !state.ConfigurationEnabled {
		result.Reasons = append(result.Reasons, packageReasonConfigurationDisabled)
	}
	if state.ConfigurationExists && !state.EnvironmentEnabled {
		result.Reasons = append(result.Reasons, packageReasonEnvironmentUnavailable)
	}
	if state.ConfigurationExists && !state.AuthorityConfigured {
		result.Reasons = append(result.Reasons, packageReasonCertificateAuthorityMissing)
	} else if state.AuthorityConfigured && !state.AuthorityAvailable {
		result.Reasons = append(result.Reasons, packageReasonCertificateAuthorityUnavailable)
	} else if state.AuthorityAvailable && !state.PrivateKeyAvailable {
		result.Reasons = append(result.Reasons, packageReasonCertificatePrivateKeyUnavailable)
	}
	availableTargets := 0
	for _, target := range agentPackageTargets {
		name, _ := agentTemplateFileName(agentmodel.AgentTypeTask, target[0], target[1])
		templateSHA256, reason, _ := inspectAgentTemplateSHA256(ctx, name)
		item := agentmodel.PackageTarget{OS: target[0], Arch: target[1], FileName: name, Version: result.Version}
		if reason == "" {
			item.Available = true
			item.TemplateSHA256 = templateSHA256
			availableTargets++
		} else {
			item.Reason = reason
		}
		result.Targets = append(result.Targets, item)
	}
	if availableTargets == 0 {
		result.Reasons = append(result.Reasons, packageReasonNoAvailableTarget)
	}
	result.Ready = len(result.Reasons) == 0 && availableTargets > 0
	return result
}

func packageReadinessError(reasons []string) error {
	if len(reasons) == 0 {
		return adminBusinessError("Agent 安装包尚未就绪，请检查服务端配置")
	}
	messages := map[string]string{
		packageReasonConfigurationNotFound:            "Agent 配置不存在",
		packageReasonConfigurationDisabled:            "Agent 配置未启用",
		packageReasonEnvironmentUnavailable:           "Agent 运行环境不存在或未启用",
		packageReasonCertificateAuthorityMissing:      "Agent 配置尚未选择客户端证书 CA",
		packageReasonCertificateAuthorityUnavailable:  "客户端证书 CA 不存在、未启用、已过期或证书无效",
		packageReasonCertificatePrivateKeyUnavailable: "客户端证书 CA 私钥缺失、无法解密或与证书不匹配",
		packageReasonNoAvailableTarget:                "服务端未部署任何可用 Agent 模板",
	}
	if message := messages[reasons[0]]; message != "" {
		return adminBusinessError(message + "，请修复后重试")
	}
	return adminBusinessError("Agent 安装包尚未就绪，请检查服务端配置")
}

func agentPackageVersion(ctx context.Context) string {
	if value, exists := os.LookupEnv("VOGO_AGENT_TEMPLATE_VERSION"); exists {
		return strings.TrimSpace(value)
	}
	return configString(ctx, "agentManager.packaging.version", "")
}

func buildAgentDownloadPackage(template []byte, input agentPackageInput) ([]byte, string, error) {
	if _, err := agentTemplateFileName(input.AgentType, input.OS, input.Arch); err != nil {
		return nil, "", err
	}
	packed, err := agentbundle.Pack(template, agentbundle.BootstrapConfig{
		TenantID: input.TenantID, Environment: input.Environment, EnrollmentToken: input.EnrollmentToken,
	})
	if err != nil {
		return nil, "", gerror.Wrap(err, "生成 Agent 配置包失败")
	}
	suffix := ""
	if input.OS == "windows" {
		suffix = ".exe"
	}
	filename := fmt.Sprintf("vogo-agent-%s-%s-%s-%s-%s%s", input.AgentType, input.TenantID, input.Environment, input.OS, input.Arch, suffix)
	return packed, filename, nil
}

func buildConfigurationPackage(
	template []byte,
	input agentPackageInput,
	activation string,
	version string,
	issueTicket func() (*agentmodel.EnrollmentTicketOutput, error),
	revokeTicket func(string) error,
) (output *agentmodel.ConfigurationPackageOutput, resultErr error) {
	activation = strings.TrimSpace(activation)
	if activation != "" && activation != "pending" && activation != "ticket" {
		return nil, adminInputError("Agent 激活方式无效")
	}

	input.EnrollmentToken = ""
	packed, filename, err := buildVerifiedAgentDownloadPackage(template, input)
	if err != nil {
		return nil, err
	}
	if activation == "" || activation == "pending" {
		return newConfigurationPackageOutput(packed, filename, version)
	}
	if issueTicket == nil || revokeTicket == nil {
		return nil, gerror.New("Agent 安装包票据生命周期未配置")
	}

	ticket, err := issueTicket()
	if err != nil {
		return nil, err
	}
	if ticket == nil {
		return nil, gerror.New("签发 Agent 接入票据未返回结果")
	}
	issuedToken := ticket.Token
	defer func() {
		if resultErr == nil {
			return
		}
		if revokeErr := revokeTicket(issuedToken); revokeErr != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("撤销未交付的 Agent 接入票据失败: %w", revokeErr))
		}
	}()
	if strings.TrimSpace(issuedToken) == "" {
		return nil, gerror.New("签发 Agent 接入票据返回空票据")
	}

	input.EnrollmentToken = issuedToken
	packed, filename, err = buildVerifiedAgentDownloadPackage(template, input)
	if err != nil {
		return nil, err
	}
	return newConfigurationPackageOutput(packed, filename, version)
}

func buildVerifiedAgentDownloadPackage(template []byte, input agentPackageInput) ([]byte, string, error) {
	packed, filename, err := buildAgentDownloadPackage(template, input)
	if err != nil {
		return nil, "", err
	}
	bootstrap, _, err := agentbundle.Read(bytes.NewReader(packed), int64(len(packed)))
	if err != nil {
		return nil, "", gerror.Wrap(err, "校验 Agent 配置包 footer 失败")
	}
	if bootstrap.TenantID != input.TenantID || bootstrap.Environment != input.Environment || bootstrap.EnrollmentToken != input.EnrollmentToken {
		return nil, "", gerror.New("校验 Agent 配置包 footer 内容失败")
	}
	return packed, filename, nil
}

func newConfigurationPackageOutput(content []byte, filename, version string) (*agentmodel.ConfigurationPackageOutput, error) {
	if len(content) == 0 || strings.TrimSpace(filename) == "" {
		return nil, gerror.New("构造 Agent 安装包响应失败")
	}
	return &agentmodel.ConfigurationPackageOutput{
		Content: content, Filename: filename, Version: version,
		SHA256: fmt.Sprintf("%x", sha256.Sum256(content)),
	}, nil
}

func (s *Service) revokeIssuedEnrollmentTicket(ctx context.Context, tenantID, token string) error {
	if strings.TrimSpace(tenantID) == "" || strings.TrimSpace(token) == "" {
		return gerror.New("撤销 Agent 接入票据的范围无效")
	}
	return s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		result, err := tx.Model(dao.AgentEnrollmentTicket.Table()).Ctx(txCtx).
			Where(do.AgentEnrollmentTicket{TenantId: tenantID, TokenHash: enrollmentTicketHash(token), Status: "issued"}).
			Data(do.AgentEnrollmentTicket{Status: "revoked", UpdatedBy: userIDFromContext(ctx)}).
			Update()
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return gerror.Newf("撤销未交付的 Agent 接入票据失败: affected=%d", affected)
		}
		return nil
	})
}

func agentTemplateFileName(agentType, targetOS, targetArch string) (string, error) {
	agentType = strings.TrimSpace(agentType)
	targetOS = strings.TrimSpace(targetOS)
	targetArch = strings.TrimSpace(targetArch)
	if agentType != agentmodel.AgentTypeTask {
		return "", adminInputError("暂不支持该 Agent 类型")
	}
	if targetOS != "linux" && targetOS != "windows" && targetOS != "darwin" {
		return "", adminInputError("Agent 操作系统无效")
	}
	if targetArch != "amd64" && targetArch != "arm64" {
		return "", adminInputError("Agent 架构无效")
	}
	suffix := ""
	if targetOS == "windows" {
		suffix = ".exe"
	}
	return fmt.Sprintf("vogo-agent-%s-%s-%s%s", agentType, targetOS, targetArch, suffix), nil
}

func readAgentTemplate(ctx context.Context, name string) ([]byte, error) {
	content, _, err := inspectAgentTemplate(ctx, name)
	return content, err
}

func requireAgentPackageTemplate(ctx context.Context, targetOS, targetArch string) ([]byte, error) {
	name, err := agentTemplateFileName(agentmodel.AgentTypeTask, targetOS, targetArch)
	if err != nil {
		return nil, err
	}
	content, _, err := inspectAgentTemplate(ctx, name)
	if err != nil {
		return nil, adminBusinessError(fmt.Sprintf("%s/%s 的 Agent 模板尚未部署或不可读，请检查服务端模板目录、文件权限和模板完整性", targetOS, targetArch))
	}
	return content, nil
}

func inspectAgentTemplate(ctx context.Context, name string) ([]byte, string, error) {
	path, reason, err := validatedAgentTemplatePath(ctx, name)
	if err != nil {
		return nil, reason, err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, packageReasonTemplateInvalid, gerror.Wrapf(err, "读取 Agent 模板内容失败: %s", name)
	}
	return content, "", nil
}

func inspectAgentTemplateSHA256(ctx context.Context, name string) (string, string, error) {
	path, reason, err := validatedAgentTemplatePath(ctx, name)
	if err != nil {
		return "", reason, err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", packageReasonTemplateInvalid, gerror.Wrapf(err, "打开 Agent 模板失败: %s", name)
	}
	defer file.Close()

	digest := sha256.New()
	if _, err = io.Copy(digest, file); err != nil {
		return "", packageReasonTemplateInvalid, gerror.Wrapf(err, "计算 Agent 模板摘要失败: %s", name)
	}
	return fmt.Sprintf("%x", digest.Sum(nil)), "", nil
}

func validatedAgentTemplatePath(ctx context.Context, name string) (string, string, error) {
	directory := configString(ctx, "agentManager.packaging.templateDir", "./agents")
	if value, exists := os.LookupEnv("VOGO_AGENT_TEMPLATE_DIR"); exists {
		directory = strings.TrimSpace(value)
	}
	if directory == "" {
		err := gerror.New("Agent 模板目录未配置")
		return "", packageReasonTemplateMissing, err
	}
	path := filepath.Join(directory, name)
	info, err := os.Lstat(path)
	if err != nil {
		return "", packageReasonTemplateMissing, gerror.Wrapf(err, "读取 Agent 模板失败: %s", name)
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxAgentTemplateBytes {
		return "", packageReasonTemplateInvalid, gerror.Newf("Agent 模板不是有效的常规文件: %s", name)
	}
	return path, "", nil
}
