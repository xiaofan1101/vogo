package service

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestBatchAttachmentSigningResolvesCredentialsOncePerDriver(t *testing.T) {
	targets := []attachmentSignTarget{
		{ID: 1, Driver: "s3", Expires: 300, Locator: testRemoteAttachmentLocator("s3", "one.png")},
		{ID: 2, Driver: "s3", Expires: 300, Locator: testRemoteAttachmentLocator("s3", "two.png")},
		{ID: 3, Driver: "minio", Expires: 300, Locator: testRemoteAttachmentLocator("minio", "three.png")},
	}
	credentialCalls := map[string]int{}
	urls, err := signAttachmentSignTargets(context.Background(), "tenant-a", targets, func(_ context.Context, tenantID, driver string) (s3Credentials, error) {
		if tenantID != "tenant-a" {
			t.Fatalf("credential tenant = %q", tenantID)
		}
		credentialCalls[driver]++
		return s3Credentials{AccessKey: "AK", SecretKey: "SK"}, nil
	})
	if err != nil {
		t.Fatalf("batch sign attachments: %v", err)
	}
	if len(urls) != len(targets) {
		t.Fatalf("signed URL count = %d, want %d", len(urls), len(targets))
	}
	if credentialCalls["s3"] != 1 || credentialCalls["minio"] != 1 {
		t.Fatalf("credential calls = %#v, want one call per driver", credentialCalls)
	}
}

func TestAttachmentBatchSigningAndLegacyLocalPathsStayOutsideTransactions(t *testing.T) {
	attachmentSource := readServiceSource(t, "attachment.go")
	batch := serviceMethodBody(t, attachmentSource, "SignURLsForTenant")
	for _, expected := range []string{"withAttachmentTenantTransaction", "loadAttachmentSignTargetsTx", "signAttachmentSignTargets"} {
		if !strings.Contains(batch, expected) {
			t.Fatalf("batch attachment signing is missing %s", expected)
		}
	}
	assertFunctionCallOutsideLiteral(t, attachmentSource, "SignURLsForTenant", "signAttachmentSignTargets")

	secureSource := readServiceSource(t, "attachment_secure.go")
	legacyLocator := serviceFunctionBody(t, secureSource, "attachmentLocatorForLegacyQueueItemTx")
	if strings.Contains(legacyLocator, "canonicalAttachmentPath") || strings.Contains(legacyLocator, "EvalSymlinks") {
		t.Fatal("legacy local locator must not resolve filesystem paths inside a tenant transaction")
	}
	download := serviceMethodBody(t, secureSource, "ResolveLocalDownload")
	if !strings.Contains(download, "loadLocalAttachmentDownloadTargetTx") || !strings.Contains(download, "resolveLocalAttachmentDownloadPath") {
		t.Fatal("local download must load metadata in a short transaction and resolve paths after commit")
	}
}

func TestMemberListUsesBatchSigningAndAvatarUploadKeepsCommittedAttachment(t *testing.T) {
	source := readServiceSource(t, "member.go")
	list := serviceMethodBody(t, source, "List")
	if !strings.Contains(list, "Attachment().SignURLsForTenant") || strings.Contains(list, "memberAvatarURL(") {
		t.Fatal("member list must batch-sign avatar attachments after loading its database snapshot")
	}
	upload := serviceMethodBody(t, source, "UploadAvatar")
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
	source := readServiceSource(t, "attachment.go")
	checks := []struct {
		method   string
		expected []string
	}{
		{method: "attachmentDriver", expected: []string{"RuntimeStringStrict", "return nil, err"}},
		{method: "Plan", expected: []string{"attachmentRuntimeInt64Strict", "uploadAllowedExtensionsStrict", "RuntimeStringStrict"}},
		{method: "planRemoteUploadObject", expected: []string{"attachmentRuntimeInt64Strict", "uploadAllowedExtensionsStrict"}},
		{method: "uploadConfigString", expected: []string{"RuntimeStringStrict"}},
		{method: "loadAttachmentSignTargetsTx", expected: []string{"attachmentConfigInt64Tx"}},
	}
	for _, check := range checks {
		var body string
		if check.method == "Plan" {
			body = source
		} else if check.method == "attachmentDriver" || check.method == "planRemoteUploadObject" || check.method == "uploadConfigString" {
			body = serviceFunctionBody(t, source, check.method)
		} else {
			body = serviceMethodBody(t, source, check.method)
		}
		for _, expected := range check.expected {
			if !strings.Contains(body, expected) {
				t.Fatalf("%s must propagate runtime configuration failures, missing %s", check.method, expected)
			}
		}
	}
}

func testRemoteAttachmentLocator(driver, name string) attachmentObjectLocator {
	return attachmentObjectLocator{
		Version:       attachmentLocatorVersion,
		Driver:        driver,
		Path:          "tenant-a/avatars/" + name,
		Endpoint:      "https://objects.example",
		Bucket:        "avatars",
		Region:        "ap-southeast-1",
		CredentialRef: "server-config:upload." + driver,
	}
}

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
