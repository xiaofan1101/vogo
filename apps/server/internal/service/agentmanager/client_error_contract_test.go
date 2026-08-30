package agentmanager

import (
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
	err := adminInputWrap("云 KMS 认证配置无效", cause)
	if gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("coded input error lost parameter code: %v", err)
	}
	if current := gerror.Current(err); current == nil || current.Error() != "云 KMS 认证配置无效" {
		t.Fatalf("client-safe message contains diagnostic cause: %v", current)
	}
	if !errors.Is(err, cause) {
		t.Fatal("wrapped diagnostic cause was lost")
	}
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

func TestPersistedTenantSchemaCorruptionRemainsInternal(t *testing.T) {
	_, err := runtimeTenantSchema(runtimeTenantRoute{SchemaMode: "isolated", SchemaName: "tenant_bad;drop"})
	if err == nil {
		t.Fatal("invalid persisted tenant schema was accepted")
	}
	if code := gerror.Code(err).Code(); code == 30005 || code == consts.CodeParamInvalid || code == consts.CodeNoPermission {
		t.Fatalf("persisted schema corruption unexpectedly carries client-safe code %d: %v", code, err)
	}
}
