package agentmanager

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

func TestClientSafeHelpersNeverExposeRawErrorMessages(t *testing.T) {
	safeHelpers := map[string]struct{}{
		"adminInputError": {}, "adminInputWrap": {}, "adminBusinessError": {}, "adminPermissionError": {},
		"publicInputError": {}, "publicInputWrap": {}, "publicAuthError": {}, "publicAdmissionError": {},
	}
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fileSet := token.NewFileSet()
		parsed, parseErr := parser.ParseFile(fileSet, path, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			helper, ok := call.Fun.(*ast.Ident)
			if !ok {
				return true
			}
			if _, safe := safeHelpers[helper.Name]; !safe {
				return true
			}
			for _, argument := range call.Args {
				if containsRawErrorMessage(argument) {
					position := fileSet.Position(call.Pos())
					t.Errorf("%s:%d: client-safe helper %s cannot expose err.Error()", path, position.Line, helper.Name)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func containsRawErrorMessage(node ast.Node) bool {
	found := false
	ast.Inspect(node, func(inner ast.Node) bool {
		call, ok := inner.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if ok && selector.Sel.Name == "Error" {
			found = true
			return false
		}
		return true
	})
	return found
}

func TestAdminInputWrapKeepsSafeMessageAndDiagnosticCause(t *testing.T) {
	cause := errors.New("KMS AccessDenied requestId=req-1 secret=must-not-reach-client")
	err := adminInputWrap("agent.kms_auth_invalid", cause)
	if gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("coded input error lost parameter code: %v", err)
	}
	if current := gerror.Current(err); current == nil || current.Error() != "云 KMS 认证配置无效" {
		t.Fatalf("client-safe message contains diagnostic cause: %v", current)
	}
	if !errors.Is(err, cause) {
		t.Fatal("wrapped diagnostic cause was lost")
	}
	reason, message, ok := inputerror.ClientText(englishContext(), err)
	if !ok || reason != "agent.kms_auth_invalid" || message != "The cloud KMS authentication settings are invalid." {
		t.Fatalf("admin error was not translated for the request language: %q %q %v", reason, message, ok)
	}
}

// 带参数的提示：ID 名称按同一语言翻译后代入；服务器日志和 Agent 通道里是中文。
func TestInvalidIDErrorsTranslateTheIDName(t *testing.T) {
	_, err := parsePositiveID("not-a-number", "agent.name_execution_id")
	if current := gerror.Current(err); current == nil || current.Error() != "执行记录 ID 无效" {
		t.Fatalf("default language message = %v", err)
	}
	reason, message, ok := inputerror.ClientText(englishContext(), err)
	if !ok || reason != "agent.id_invalid" || message != "Execution ID is invalid." {
		t.Fatalf("ClientText = %q %q %v", reason, message, ok)
	}
	if wire := safeWireError(err); wire.Message != "执行记录 ID 无效" || strings.Contains(wire.Message, "not-a-number") {
		t.Fatalf("Agent wire message = %#v", wire)
	}
	_, message, _ = inputerror.ClientText(englishContext(), ensurePositiveID(0, "agent.name_node_id"))
	if message != "Agent node ID is invalid." {
		t.Fatalf("node ID message = %q", message)
	}
}

// 安装包未就绪的每种原因都有登记的提示，没有登记的原因用通用提示。
func TestPackageReadinessReasonsHaveRegisteredMessages(t *testing.T) {
	for _, reason := range []string{
		packageReasonConfigurationNotFound, packageReasonConfigurationDisabled, packageReasonEnvironmentUnavailable,
		packageReasonCertificateAuthorityMissing, packageReasonCertificateAuthorityUnavailable,
		packageReasonCertificatePrivateKeyUnavailable, packageReasonNoAvailableTarget,
	} {
		key := packageReadinessErrorKeys[reason]
		if !i18n.Has(key) {
			t.Fatalf("readiness reason %s has no registered message: %q", reason, key)
		}
		if got, _, _ := inputerror.ClientText(englishContext(), packageReadinessError([]string{reason})); got != key {
			t.Fatalf("readiness reason %s returned %q", reason, got)
		}
	}
	for _, reasons := range [][]string{nil, {packageReasonTemplateMissing}} {
		if got, _, _ := inputerror.ClientText(englishContext(), packageReadinessError(reasons)); got != "agent.package_not_ready" {
			t.Fatalf("reasons %v returned %q", reasons, got)
		}
	}
}

func englishContext() context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
}

func TestInfrastructureFailuresRemainGenericOnAgentWire(t *testing.T) {
	for _, testCase := range []struct {
		name   string
		cause  error
		secret string
	}{
		{name: "database", cause: errors.New("pq: password=db-secret SELECT private_table"), secret: "db-secret"},
		{name: "kms", cause: errors.New("KMS AccessDenied requestId=req-2 accessKey=kms-secret"), secret: "kms-secret"},
		{name: "tls", cause: errors.New("tls: private key parse failed tls-secret"), secret: "tls-secret"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			wire := safeWireError(testCase.cause)
			if wire.Code != consts.CodeError || wire.Message != internalWireErrorMessage || !wire.Retryable {
				t.Fatalf("internal failure reached Agent wire: %#v", wire)
			}
			if strings.Contains(wire.Message, testCase.secret) {
				t.Fatalf("internal cause leaked to Agent wire: %#v", wire)
			}
		})
	}
}
