package agentmanager

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	agentbundle "vogo-agent-bundle"
	agentmodel "vogo/internal/model/agentmanager"
)

// useAgentTemplateDir 把配置里的 Agent 模板目录指向 directory，测试结束后恢复原配置。
func useAgentTemplateDir(t *testing.T, directory string) {
	t.Helper()
	useAgentManagerConfig(t, map[string]any{"packaging": map[string]any{"templateDir": directory}})
}

func TestAgentPackageReadinessReportsConfigurationCAAndTemplateState(t *testing.T) {
	templateDir := t.TempDir()
	useAgentTemplateDir(t, templateDir)
	templateName := "vogo-agent-task-linux-amd64"
	template := []byte("agent-template")
	if err := os.WriteFile(filepath.Join(templateDir, templateName), template, 0o600); err != nil {
		t.Fatal(err)
	}

	state := agentPackageReadinessState{
		ConfigurationExists:  true,
		ConfigurationEnabled: true,
		EnvironmentEnabled:   true,
		AuthorityConfigured:  true,
		AuthorityAvailable:   true,
		PrivateKeyAvailable:  true,
	}
	readiness := buildAgentPackageReadiness(context.Background(), state, "release-1")
	if !readiness.Ready || len(readiness.Reasons) != 0 || len(readiness.Targets) != 6 {
		t.Fatalf("unexpected readiness: %#v", readiness)
	}
	var linuxAMD64 *agentmodel.PackageTarget
	for index := range readiness.Targets {
		if readiness.Targets[index].OS == "linux" && readiness.Targets[index].Arch == "amd64" {
			linuxAMD64 = &readiness.Targets[index]
			break
		}
	}
	wantHash := fmt.Sprintf("%x", sha256.Sum256(template))
	if linuxAMD64 == nil || !linuxAMD64.Available || linuxAMD64.Version != "release-1" || linuxAMD64.TemplateSHA256 != wantHash {
		t.Fatalf("available target metadata mismatch: %#v", linuxAMD64)
	}
	for _, target := range readiness.Targets {
		if target.OS == "linux" && target.Arch == "amd64" {
			continue
		}
		if target.Available || target.Reason != packageReasonTemplateMissing {
			t.Fatalf("missing template must have a stable reason code: %#v", target)
		}
	}

	state.AuthorityConfigured = false
	readiness = buildAgentPackageReadiness(context.Background(), state, "release-1")
	if readiness.Ready || !slices.Contains(readiness.Reasons, packageReasonCertificateAuthorityMissing) {
		t.Fatalf("missing CA must make the package unavailable: %#v", readiness)
	}
}

const (
	// streamedTemplateBytes 是摘要测试用的模板大小（稀疏文件，不占磁盘）。
	streamedTemplateBytes = 64 << 20
	// streamedTemplateAllocationLimit 是算一次摘要允许分配的内存：按流读取只用几十 KiB 的缓冲，整个读进内存至少是模板大小。
	streamedTemplateAllocationLimit = streamedTemplateBytes / 4
)

// 就绪检查要列出每个目标模板的 SHA-256。模板最大 512 MiB、最多 6 个，摘要要按流读取计算，不能把模板整个读进内存：
// 检查一个 64 MiB 的模板，分配的内存远小于模板大小，摘要和整个文件的 SHA-256 一致。
func TestAgentPackageReadinessHashesTemplatesWithoutLoadingThemIntoMemory(t *testing.T) {
	directory := t.TempDir()
	useAgentTemplateDir(t, directory)
	name, err := agentTemplateFileName(agentmodel.AgentTypeTask, "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, name), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(filepath.Join(directory, name), streamedTemplateBytes); err != nil {
		t.Fatal(err)
	}
	want := zeroFileSHA256(streamedTemplateBytes)

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	readiness := buildAgentPackageReadiness(context.Background(), agentPackageReadinessState{ConfigurationExists: true, ConfigurationEnabled: true,
		EnvironmentEnabled: true, AuthorityConfigured: true, AuthorityAvailable: true, PrivateKeyAvailable: true}, "release-1")
	runtime.ReadMemStats(&after)

	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > streamedTemplateAllocationLimit {
		t.Errorf("hashing a %d-byte template allocated %d bytes; the template must be streamed, not loaded into memory", streamedTemplateBytes, allocated)
	}
	for _, target := range readiness.Targets {
		if target.FileName == name && target.TemplateSHA256 != want {
			t.Errorf("template digest = %q, want the SHA-256 of the whole file %q", target.TemplateSHA256, want)
		}
	}
}

// zeroFileSHA256 分块计算 size 个零字节的 SHA-256，不一次分配整个文件大小的内存。
func zeroFileSHA256(size int) string {
	digest := sha256.New()
	chunk := make([]byte, 1<<20)
	for written := 0; written < size; written += len(chunk) {
		digest.Write(chunk[:min(len(chunk), size-written)])
	}
	return fmt.Sprintf("%x", digest.Sum(nil))
}

func TestAgentPackageDownloadRejectsUnavailableTargetWithActionableError(t *testing.T) {
	useAgentTemplateDir(t, t.TempDir())
	_, err := requireAgentPackageTemplate(context.Background(), "linux", "amd64")
	if err == nil || !strings.Contains(err.Error(), "linux/amd64") || !strings.Contains(err.Error(), "Agent 模板") {
		t.Fatalf("missing target error must be actionable without exposing a filesystem path: %v", err)
	}
}

func TestPackagedAgentTemplateLoadsEmbeddedResourcesAndFooter(t *testing.T) {
	templatePath := os.Getenv("VOGO_AGENT_TEMPLATE_INTEGRATION")
	if templatePath == "" {
		t.Skip("set VOGO_AGENT_TEMPLATE_INTEGRATION to a template for a release integration test")
	}
	template, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatal(err)
	}
	packed, _, err := buildAgentDownloadPackage(template, agentPackageInput{
		TenantID: "tenant-a", Environment: "integration", AgentType: "task",
		OS: runtime.GOOS, Arch: runtime.GOARCH,
	})
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	binaryPath := filepath.Join(directory, "vogo-agent-task")
	if runtime.GOOS == "windows" {
		binaryPath += ".exe"
	}
	if err = os.WriteFile(binaryPath, packed, 0o700); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(binaryPath, "-health-check")
	command.Dir = directory
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("packaged Agent health check failed: %v\n%s", err, output)
	}
	if strings.TrimSpace(string(output)) != "healthy" {
		t.Fatalf("packaged Agent health output=%q", output)
	}
}

func TestBuildAgentDownloadPackageAppendsOnlyTenantBootstrapValues(t *testing.T) {
	template := []byte("prebuilt-task-agent")
	packed, filename, err := buildAgentDownloadPackage(template, agentPackageInput{
		TenantID: "tenant-a", Environment: "production-a", AgentType: "task",
		OS: "linux", Arch: "amd64", EnrollmentToken: "one-time-ticket",
	})
	if err != nil {
		t.Fatal(err)
	}
	if filename != "vogo-agent-task-tenant-a-production-a-linux-amd64" {
		t.Fatalf("filename=%q", filename)
	}
	if !bytes.HasPrefix(packed, template) {
		t.Fatal("prebuilt Agent template was changed")
	}
	config, _, err := agentbundle.Read(bytes.NewReader(packed), int64(len(packed)))
	if err != nil {
		t.Fatal(err)
	}
	if config.TenantID != "tenant-a" || config.Environment != "production-a" || config.EnrollmentToken != "one-time-ticket" {
		t.Fatalf("bundle=%+v", config)
	}
}

func TestConfigurationPackageValidatesTicketlessFooterBeforeIssuingTicket(t *testing.T) {
	corruptTemplate, err := agentbundle.Pack([]byte("prebuilt-task-agent"), agentbundle.BootstrapConfig{
		TenantID: "tenant-a", Environment: "production-a",
	})
	if err != nil {
		t.Fatal(err)
	}
	corruptTemplate[len("prebuilt-task-agent")] ^= 0xff

	issued := 0
	revoked := 0
	_, err = buildConfigurationPackage(corruptTemplate, agentPackageInput{
		TenantID: "tenant-a", Environment: "production-a", AgentType: "task", OS: "linux", Arch: "amd64",
	}, "ticket", "release-1", func() (*agentmodel.EnrollmentTicketOutput, error) {
		issued++
		return &agentmodel.EnrollmentTicketOutput{Token: "must-not-be-issued"}, nil
	}, func(string) error {
		revoked++
		return nil
	})
	if err == nil {
		t.Fatal("corrupt template was accepted")
	}
	if issued != 0 || revoked != 0 {
		t.Fatalf("ticket lifecycle ran before template validation: issued=%d revoked=%d", issued, revoked)
	}
}

func TestConfigurationPackageRevokesIssuedTicketWhenFinalFooterBuildFails(t *testing.T) {
	token := strings.Repeat("x", agentbundle.MaxEnrollmentTokenBytes+1)
	revokedToken := ""
	_, err := buildConfigurationPackage([]byte("prebuilt-task-agent"), agentPackageInput{
		TenantID: "tenant-a", Environment: "production-a", AgentType: "task", OS: "linux", Arch: "amd64",
	}, "ticket", "release-1", func() (*agentmodel.EnrollmentTicketOutput, error) {
		return &agentmodel.EnrollmentTicketOutput{Token: token}, nil
	}, func(value string) error {
		revokedToken = value
		return nil
	})
	if err == nil {
		t.Fatal("oversized enrollment token was accepted")
	}
	if revokedToken != token {
		t.Fatal("issued ticket was not revoked after the final package build failed")
	}
}

func TestConfigurationPackageKeepsBuildAndRevocationFailuresForDiagnostics(t *testing.T) {
	token := strings.Repeat("x", agentbundle.MaxEnrollmentTokenBytes+1)
	_, err := buildConfigurationPackage([]byte("prebuilt-task-agent"), agentPackageInput{
		TenantID: "tenant-a", Environment: "production-a", AgentType: "task", OS: "linux", Arch: "amd64",
	}, "ticket", "release-1", func() (*agentmodel.EnrollmentTicketOutput, error) {
		return &agentmodel.EnrollmentTicketOutput{Token: token}, nil
	}, func(string) error {
		return errors.New("database unavailable while revoking")
	})
	if err == nil || !strings.Contains(err.Error(), "enrollment token exceeds") || !strings.Contains(err.Error(), "database unavailable while revoking") {
		t.Fatalf("package/revocation diagnostic causes were not both preserved: %v", err)
	}
}

func TestConfigurationPackageKeepsIssuedTicketAfterVerifiedPackageConstruction(t *testing.T) {
	revoked := 0
	output, err := buildConfigurationPackage([]byte("prebuilt-task-agent"), agentPackageInput{
		TenantID: "tenant-a", Environment: "production-a", AgentType: "task", OS: "linux", Arch: "amd64",
	}, "ticket", "release-1", func() (*agentmodel.EnrollmentTicketOutput, error) {
		return &agentmodel.EnrollmentTicketOutput{Token: "one-time-ticket"}, nil
	}, func(string) error {
		revoked++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if revoked != 0 {
		t.Fatal("successful package construction revoked its enrollment ticket")
	}
	config, _, err := agentbundle.Read(bytes.NewReader(output.Content), int64(len(output.Content)))
	if err != nil {
		t.Fatal(err)
	}
	if config.EnrollmentToken != "one-time-ticket" || output.Version != "release-1" {
		t.Fatalf("package output=%+v bootstrap=%+v", output, config)
	}
}

func TestAgentTemplateNameIsClosedOverSupportedTargets(t *testing.T) {
	for _, test := range []struct {
		agentType string
		os        string
		arch      string
		want      string
	}{
		{"task", "linux", "amd64", "vogo-agent-task-linux-amd64"},
		{"task", "linux", "arm64", "vogo-agent-task-linux-arm64"},
		{"task", "windows", "amd64", "vogo-agent-task-windows-amd64.exe"},
		{"task", "darwin", "arm64", "vogo-agent-task-darwin-arm64"},
	} {
		got, err := agentTemplateFileName(test.agentType, test.os, test.arch)
		if err != nil || got != test.want {
			t.Fatalf("target %s/%s/%s: got=%q err=%v", test.agentType, test.os, test.arch, got, err)
		}
	}
	for _, target := range [][3]string{{"../task", "linux", "amd64"}, {"task", "freebsd", "amd64"}, {"task", "linux", "386"}} {
		if _, err := agentTemplateFileName(target[0], target[1], target[2]); err == nil {
			t.Fatalf("unsupported target accepted: %v", target)
		}
	}
}
