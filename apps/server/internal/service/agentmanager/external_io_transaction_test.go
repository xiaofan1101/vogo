package agentmanager

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

func TestConfigurationSecretTestRunsKMSOutsideTenantTransaction(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "secret_check.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	var inspect func(ast.Node, bool)
	inspect = func(node ast.Node, insideFunctionLiteral bool) {
		if node == nil {
			return
		}
		if _, ok := node.(*ast.FuncLit); ok {
			insideFunctionLiteral = true
		}
		if call, ok := node.(*ast.CallExpr); ok {
			if name, ok := call.Fun.(*ast.Ident); ok && name.Name == "testStoredSecret" {
				found = true
				if insideFunctionLiteral {
					t.Error("KMS secret test must run after the bounded tenant transaction has closed")
				}
			}
		}
		ast.Inspect(node, func(child ast.Node) bool {
			if child == nil || child == node {
				return true
			}
			inspect(child, insideFunctionLiteral)
			return false
		})
	}
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Name.Name != "ConfigurationSecretTest" {
			continue
		}
		inspect(function.Body, false)
	}
	if !found {
		t.Fatal("ConfigurationSecretTest no longer calls testStoredSecret")
	}
}

func TestGatewayCertificateAdminIOFollowsIndependentDatabaseTransactions(t *testing.T) {
	source := readAgentManagerSource(t, "gateway_certificate.go")
	// 网关证书存在平台租户的系统配置里：读写都走 withGatewayCertificateTx，它开一个独立的平台租户短事务。
	if helper := agentManagerFunctionBody(t, source, "withGatewayCertificateTx"); !strings.Contains(helper, "gdb.PropagationRequiresNew") || !strings.Contains(helper, "consts.DefaultTenantId") {
		t.Fatal("gateway certificate storage must use an independent platform-tenant transaction")
	}
	for _, functionName := range []string{
		"loadGatewayCertificateRecord",
		"storeGatewayCertificateRecord",
		"rotateGatewayCertificateRecord",
	} {
		if body := agentManagerFunctionBody(t, source, functionName); !strings.Contains(body, "withGatewayCertificateTx(") {
			t.Fatalf("%s must use an independent short transaction through withGatewayCertificateTx", functionName)
		}
	}

	save := agentManagerMethodBody(t, source, "PlatformGatewayCertificateSave")
	storeIndex := strings.Index(save, "storeGatewayCertificateRecord")
	installIndex := strings.Index(save, "installGatewayCertificateRecord")
	startIndex := strings.Index(save, "startGateway")
	if storeIndex < 0 || installIndex < storeIndex || startIndex < installIndex {
		t.Fatal("gateway certificate must commit its record before installing it or starting the listener")
	}

	status := agentManagerMethodBody(t, source, "PlatformGatewayCertificateStatus")
	loadIndex := strings.Index(status, "gatewayRecordLoader")
	fileIndex := strings.Index(status, "os.ReadFile")
	if loadIndex < 0 || fileIndex < loadIndex {
		t.Fatal("gateway certificate status must close its record transaction before reading certificate files")
	}
}

func TestGatewayCertificateSaveHandsOnlyNonSensitiveSummaryToTheOperationLog(t *testing.T) {
	source := readAgentManagerSource(t, "gateway_certificate.go")
	save := agentManagerMethodBody(t, source, "PlatformGatewayCertificateSave")
	for _, expected := range []string{"operlog.Require(ctx)", "operlog.Record(ctx, \"agent_gateway_certificate\"", "gatewayCertificateAuditSummary(record)"} {
		if !strings.Contains(save, expected) {
			t.Fatalf("gateway certificate save must hand its summary to the operation log, missing %s", expected)
		}
	}

	summary := agentManagerFunctionBody(t, source, "gatewayCertificateAuditSummary")
	for _, expected := range []string{"Fingerprint", "Subject", "NotBefore", "NotAfter", "RootFingerprint", "ChainCertificateCount"} {
		if !strings.Contains(summary, expected) {
			t.Fatalf("gateway certificate audit summary is missing %s", expected)
		}
	}
	for _, forbidden := range []string{"CertificatePEM", "PrivateKeyEnvelope", "certificatePEM", "privateKeyPEM"} {
		if strings.Contains(summary, forbidden) {
			t.Fatalf("gateway certificate audit summary must never contain %s", forbidden)
		}
	}
}

func TestAgentNodeDisconnectRunsAfterIndependentTenantTransaction(t *testing.T) {
	helperSource := readAgentManagerSource(t, "admin_helpers.go")
	helper := agentManagerMethodBody(t, helperSource, "withNewTenant")
	for _, expected := range []string{"withTenantPropagation", "gdb.PropagationRequiresNew"} {
		if !strings.Contains(helper, expected) {
			t.Fatalf("withNewTenant must use an independent short transaction, missing %s", expected)
		}
	}
	transactionHelper := agentManagerMethodBody(t, helperSource, "withTenantPropagation")
	if !strings.Contains(transactionHelper, "TransactionWithOptions") {
		t.Fatal("Agent Manager tenant transaction helper must honor explicit propagation options")
	}

	nodeSource := readAgentManagerSource(t, "admin_node.go")
	for _, methodName := range []string{"NodeStatus", "NodeDelete"} {
		body := agentManagerMethodBody(t, nodeSource, methodName)
		transactionIndex := strings.Index(body, "s.withNewTenant")
		disconnectIndex := strings.Index(body, "s.registry.Disconnect")
		if transactionIndex < 0 || disconnectIndex < transactionIndex {
			t.Fatalf("%s must disconnect WebSockets only after its independent transaction commits", methodName)
		}
	}
}

func TestPlatformRuntimeEnvironmentMutationsWriteMetadataOnlyAudit(t *testing.T) {
	source := readAgentManagerSource(t, "admin_environment.go")
	for _, methodName := range []string{
		"PlatformRuntimeEnvironmentSave",
		"PlatformRuntimeEnvironmentStatus",
		"PlatformRuntimeEnvironmentDelete",
	} {
		body := agentManagerMethodBody(t, source, methodName)
		if !strings.Contains(body, "operlog.Require(ctx)") || !strings.Contains(body, "recordPlatformRuntimeEnvironmentAudit") {
			t.Fatalf("%s must check the operation log first and hand over the change after a successful mutation", methodName)
		}
	}

	audit := agentManagerFunctionBody(t, source, "recordPlatformRuntimeEnvironmentAudit")
	for _, expected := range []string{"operlog.Record(ctx, \"agent_runtime_environment\"", "tenantId", "environmentId", "environmentCode", "status"} {
		if !strings.Contains(audit, expected) {
			t.Fatalf("runtime environment operation log change is missing %s", expected)
		}
	}
	for _, forbidden := range []string{"Description", "Settings", "Credential", "Secret", "PrivateKey", "RemoteConfig"} {
		if strings.Contains(audit, forbidden) {
			t.Fatalf("runtime environment platform audit must never contain %s", forbidden)
		}
	}
}

func readAgentManagerSource(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func agentManagerFunctionBody(t *testing.T, source, name string) string {
	t.Helper()
	return agentManagerFunctionBodyByReceiver(t, source, name, false)
}

func agentManagerMethodBody(t *testing.T, source, name string) string {
	t.Helper()
	return agentManagerFunctionBodyByReceiver(t, source, name, true)
}

func agentManagerFunctionBodyByReceiver(t *testing.T, source, name string, method bool) string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), "service.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, declaration := range parsed.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Name.Name != name || (function.Recv != nil) != method {
			continue
		}
		return source[function.Body.Pos()-1 : function.Body.End()-1]
	}
	t.Fatalf("function %s not found", name)
	return ""
}
