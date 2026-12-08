package attachment

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"vogo/internal/testutil/sourcecheck"
)

func TestBatchAttachmentSigningResolvesCredentialsOncePerStorageConfig(t *testing.T) {
	targets := []AttachmentSignTarget{
		{ID: 1, Driver: "s3", Expires: 300, Locator: testRemoteAttachmentLocator("s3", "one.png")},
		{ID: 2, Driver: "s3", Expires: 300, Locator: testRemoteAttachmentLocator("s3", "two.png")},
		{ID: 3, Driver: "minio", Expires: 300, Locator: testRemoteAttachmentLocator("minio", "three.png")},
	}
	credentialCalls := map[string]int{}
	urls, err := signAttachmentSignTargets(context.Background(), "tenant-a", targets, func(_ context.Context, locator AttachmentObjectLocator) (storageCredentials, error) {
		credentialCalls[locator.CredentialRef]++
		return storageCredentials{AccessKey: "AK", SecretKey: "SK"}, nil
	})
	if err != nil {
		t.Fatalf("batch sign attachments: %v", err)
	}
	if len(urls) != len(targets) {
		t.Fatalf("signed URL count = %d, want %d", len(urls), len(targets))
	}
	if credentialCalls[StorageCredentialRef(11)] != 1 || credentialCalls[StorageCredentialRef(12)] != 1 {
		t.Fatalf("credential calls = %#v, want one call per storage config", credentialCalls)
	}
}

func TestAttachmentBatchSigningAndLocalPathsStayOutsideTransactions(t *testing.T) {
	attachmentSource := sourcecheck.Read(t, "attachment.go")
	batch := sourcecheck.MethodBody(t, attachmentSource, "SignURLsForTenant")
	for _, expected := range []string{"WithAttachmentTenantTransaction", "loadAttachmentSignTargetsTx", "signAttachmentSignTargets"} {
		if !strings.Contains(batch, expected) {
			t.Fatalf("batch attachment signing is missing %s", expected)
		}
	}
	assertFunctionCallOutsideLiteral(t, attachmentSource, "SignURLsForTenant", "signAttachmentSignTargets")

	secureSource := sourcecheck.Read(t, "attachment_secure.go")
	if strings.Contains(secureSource, "attachmentLocatorForLegacyQueueItemTx") || strings.Contains(secureSource, "SnapshotOrLegacy") {
		t.Fatal("attachment access must require the persisted locator snapshot")
	}
	download := sourcecheck.MethodBody(t, secureSource, "ResolveLocalDownload")
	if !strings.Contains(download, "loadLocalAttachmentDownloadTargetTx") || !strings.Contains(download, "ResolveLocalAttachmentDownloadPath") {
		t.Fatal("local download must load metadata in a short transaction and resolve paths after commit")
	}
}

func TestMemberListUsesBatchSigningAndAvatarUploadKeepsCommittedAttachment(t *testing.T) {
	source := sourcecheck.Read(t, "../../member/member.go")
	list := sourcecheck.MethodBody(t, source, "List")
	if !strings.Contains(list, "Attachment().SignURLsForTenant") || strings.Contains(list, "memberAvatarURL(") {
		t.Fatal("member list must batch-sign avatar attachments after loading its database snapshot")
	}
	upload := sourcecheck.MethodBody(t, source, "UploadAvatar")
	for _, expected := range []string{
		"生成会员头像访问地址失败",
		"return &model.MemberAvatarUploadOutput{AttachmentId: attachmentId}, nil",
	} {
		if !strings.Contains(upload, expected) {
			t.Fatalf("avatar upload must preserve the committed attachment when preview signing fails, missing %s", expected)
		}
	}
}

func TestAttachmentUploadAndSigningPropagateRuntimeConfigErrors(t *testing.T) {
	source := sourcecheck.Read(t, "attachment.go")
	checks := []struct {
		method   string
		expected []string
	}{
		{method: "storeAttachmentSource", expected: []string{"DefaultStorageConfig(ctx)", "AttachmentDriverFor(storage)", "return 0, err"}},
		{method: "Plan", expected: []string{"attachmentRuntimeInt64Strict", "uploadAllowedExtensionsStrict"}},
		{method: "planRemoteUploadObject", expected: []string{"checkPlannedUploadSize", "uploadAllowedExtensionsStrict"}},
		{method: "checkPlannedUploadSize", expected: []string{"attachmentRuntimeInt64Strict"}},
		{method: "loadAttachmentSignTargetsTx", expected: []string{"attachmentConfigInt64Tx"}},
	}
	for _, check := range checks {
		var body string
		if check.method == "Plan" {
			body = source
		} else if check.method == "planRemoteUploadObject" || check.method == "checkPlannedUploadSize" {
			body = sourcecheck.FunctionBody(t, source, check.method)
		} else {
			body = sourcecheck.MethodBody(t, source, check.method)
		}
		for _, expected := range check.expected {
			if !strings.Contains(body, expected) {
				t.Fatalf("%s must propagate runtime configuration failures, missing %s", check.method, expected)
			}
		}
	}
}

func testRemoteAttachmentLocator(driver, name string) AttachmentObjectLocator {
	return AttachmentObjectLocator{
		Version:       AttachmentLocatorVersion,
		Driver:        driver,
		Path:          "tenant-a/avatars/" + name,
		Endpoint:      "https://objects.example",
		Bucket:        "avatars",
		Region:        "ap-southeast-1",
		CredentialRef: testStorageRefs[driver],
	}
}

// 测试中 s3 与 minio 分别属于两套存储配置。
var testStorageRefs = map[string]string{"s3": StorageCredentialRef(11), "minio": StorageCredentialRef(12)}

func assertFunctionCallOutsideLiteral(t *testing.T, source, method, callName string) {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), "service.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, declaration := range parsed.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Recv == nil || function.Name.Name != method {
			continue
		}
		var inspect func(ast.Node, bool)
		inspect = func(node ast.Node, insideLiteral bool) {
			if node == nil {
				return
			}
			if _, ok := node.(*ast.FuncLit); ok {
				insideLiteral = true
			}
			if call, ok := node.(*ast.CallExpr); ok {
				if identifier, ok := call.Fun.(*ast.Ident); ok && identifier.Name == callName {
					found = true
					if insideLiteral {
						t.Errorf("%s must run outside transaction callbacks", callName)
					}
				}
			}
			ast.Inspect(node, func(child ast.Node) bool {
				if child == nil || child == node {
					return true
				}
				inspect(child, insideLiteral)
				return false
			})
		}
		inspect(function.Body, false)
	}
	if !found {
		t.Fatalf("%s no longer calls %s", method, callName)
	}
}
