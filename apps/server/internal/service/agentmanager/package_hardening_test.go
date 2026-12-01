package agentmanager

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/testutil/pgtest"
)

// 修复前就绪检查每次请求都把全部目标模板（最多 6 个、每个最大 512 MiB）完整读一遍算摘要。
// 模板没有变化（大小和修改时间相同）时应复用上次的摘要；替换模板后重新计算。
func TestTemplateDigestIsReusedUntilTheTemplateChanges(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("VOGO_AGENT_TEMPLATE_DIR", directory)
	name, err := agentTemplateFileName(agentmodel.AgentTypeTask, "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, name)
	original := time.Now().Add(-time.Hour).Truncate(time.Second)
	writeTemplate := func(content string, modTime time.Time) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, modTime, modTime); err != nil {
			t.Fatal(err)
		}
	}
	digestOf := func(content string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(content))) }
	inspect := func() string {
		t.Helper()
		digest, reason, err := inspectAgentTemplateSHA256(context.Background(), name)
		if err != nil || reason != "" {
			t.Fatalf("inspect template: reason=%s err=%v", reason, err)
		}
		return digest
	}

	writeTemplate("template-a", original)
	if inspect() != digestOf("template-a") {
		t.Fatal("first inspection must hash the template")
	}
	writeTemplate("template-b", original)
	if inspect() != digestOf("template-a") {
		t.Fatal("an unchanged size and modification time must reuse the cached digest instead of reading the file again")
	}
	writeTemplate("template-b", original.Add(time.Minute))
	if inspect() != digestOf("template-b") {
		t.Fatal("a replaced template must be hashed again")
	}
}

// 修复前生成安装包没有并发上限：每次都把最大 512 MiB 的模板读进内存再打包，多个请求同时生成会耗尽内存。
func TestPackageGenerationIsLimitedToTheBuildSlots(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	for range cap(agentPackageBuildSlots) {
		agentPackageBuildSlots <- struct{}{}
	}
	t.Cleanup(func() {
		for range cap(agentPackageBuildSlots) {
			<-agentPackageBuildSlots
		}
	})
	_, err := New().ConfigurationPackage(platformAdmin(), agentmodel.ConfigurationPackageInput{ConfigurationId: 1, OS: "linux", Arch: "amd64"})
	if err == nil || !strings.Contains(err.Error(), "繁忙") {
		t.Fatalf("a package request beyond the build slots must be rejected as busy, got %v", err)
	}
}
