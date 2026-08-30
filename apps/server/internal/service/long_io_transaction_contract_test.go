package service

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

func TestTenantBackupTransferLoadsRecordInIndependentShortTransaction(t *testing.T) {
	source := readServiceSource(t, "tenant_backup.go")
	for _, method := range []string{"Restore", "Download"} {
		body := serviceMethodBody(t, source, method)
		if !strings.Contains(body, "loadTenantBackupRecordInShortTransaction") {
			t.Fatalf("TenantBackup.%s must close its record transaction before file or response I/O", method)
		}
	}

	helper := serviceFunctionBody(t, source, "loadTenantBackupRecordInShortTransaction")
	for _, expected := range []string{"TransactionWithOptions", "gdb.PropagationRequiresNew", "dbmodel.PublicTX(ctx, tx, dao.TenantBackupRecord)"} {
		if !strings.Contains(helper, expected) {
			t.Fatalf("backup record loader must use an explicit independent public-schema transaction, missing %s", expected)
		}
	}
	restore := serviceMethodBody(t, source, "restoreFromPath")
	readIndex := strings.Index(restore, "os.ReadFile")
	transactionIndex := strings.Index(restore, "g.DB().Transaction")
	if readIndex < 0 || transactionIndex < 0 || readIndex > transactionIndex {
		t.Fatal("backup file reading and parsing must finish before the atomic restore transaction starts")
	}
}

func TestGeneratorExecuteKeepsProcessAndFilesystemIOOutsideTenantTransactions(t *testing.T) {
	source := readServiceSource(t, "gen.go")
	execute := serviceMethodBody(t, source, "Execute")
	for _, forbidden := range []string{"dao.GenCodes.Ctx", "ensureGeneratedMenu("} {
		if strings.Contains(execute, forbidden) {
			t.Fatalf("Gen.Execute must defer database finalization to an independent short transaction; found %s", forbidden)
		}
	}
	if !strings.Contains(execute, "finalizeGenerationInNewTenantTransaction") {
		t.Fatal("Gen.Execute must finalize generated menu and status in an independent short transaction")
	}
	assertCallOutsideFunctionLiteral(t, source, "Execute", "CommandContext")
	assertCallOutsideFunctionLiteral(t, source, "Execute", "WriteFile")

	loader := serviceMethodBody(t, source, "loadGenerationData")
	if !strings.Contains(loader, "WithTenantContext") || !strings.Contains(loader, ".TX(tx)") {
		t.Fatal("generation configuration must be loaded through a bounded tenant transaction")
	}
	finalizer := serviceMethodBody(t, source, "finalizeGenerationInNewTenantTransaction")
	for _, expected := range []string{"WithNewTenantContext", "ensureGeneratedMenuTx", "dao.GenCodes.Ctx(ctx).TX(tx)"} {
		if !strings.Contains(finalizer, expected) {
			t.Fatalf("generation finalizer is missing %s", expected)
		}
	}
	tenantScope := readServiceSource(t, "tenant_scope.go")
	newTenantTransaction := serviceMethodBody(t, tenantScope, "WithNewTenantContext")
	for _, expected := range []string{"TransactionWithOptions", "gdb.PropagationRequiresNew", "setTenantScopeTx"} {
		if !strings.Contains(newTenantTransaction, expected) {
			t.Fatalf("independent tenant finalization helper is missing %s", expected)
		}
	}
}

func TestAgentPackageReadinessStreamsTemplateHashesOutsideTenantTransactions(t *testing.T) {
	source := readServiceSource(t, "agentmanager/package.go")
	readiness := serviceMethodBody(t, source, "ConfigurationPackageReadiness")
	if !strings.Contains(readiness, "loadAgentPackageReadinessState") || !strings.Contains(readiness, "buildAgentPackageReadiness") {
		t.Fatal("package readiness must load its database snapshot before inspecting template files")
	}

	builder := serviceFunctionBody(t, source, "buildAgentPackageReadiness")
	if !strings.Contains(builder, "inspectAgentTemplateSHA256") {
		t.Fatal("package readiness must stream template hashes instead of loading every binary into memory")
	}
	for _, forbidden := range []string{"inspectAgentTemplate(ctx", "sha256.Sum256(content)"} {
		if strings.Contains(builder, forbidden) {
			t.Fatalf("package readiness must not retain template binaries in memory: found %s", forbidden)
		}
	}

	loader := serviceMethodBody(t, source, "loadAgentPackageReadinessState")
	for _, forbidden := range []string{"parseCACertificate", "DecryptWithKeyring", "parsePrivateKey"} {
		if strings.Contains(loader, forbidden) {
			t.Fatalf("CA parsing and decryption must run after the readiness snapshot transaction commits: found %s", forbidden)
		}
	}
}

func TestMonitorClosesTenantTransactionBeforeSystemAndRedisIO(t *testing.T) {
	source := readServiceSource(t, "monitor.go")
	body := serviceMethodBody(t, source, "GetServerInfo")
	transactionIndex := strings.Index(body, "WithTenantContext")
	diskIndex := strings.Index(body, "buildDiskInfo")
	redisIndex := strings.Index(body, "buildRedisInfo")
	if transactionIndex < 0 || diskIndex < 0 || redisIndex < 0 {
		t.Fatal("monitor must use a bounded tenant transaction followed by system and Redis probes")
	}
	if transactionIndex > diskIndex || transactionIndex > redisIndex {
		t.Fatal("monitor system and Redis probes must run after the tenant transaction commits")
	}

	query := serviceFunctionBody(t, source, "buildSlowRequestInfoTx")
	if !strings.Contains(query, ".TX(tx)") {
		t.Fatal("monitor database queries must bind explicitly to the bounded tenant transaction")
	}
}

func TestCSVExportsStageBoundedPagesBeforePublishingResponse(t *testing.T) {
	for _, file := range []string{"user.go", "member.go"} {
		source := readServiceSource(t, file)
		body := serviceMethodBody(t, source, "ExportCSV")
		for _, expected := range []string{"prepareCSVDownload", ".Flush()"} {
			if !strings.Contains(body, expected) {
				t.Fatalf("%s ExportCSV must stage each bounded page before publishing the response, missing %s", file, expected)
			}
		}
		for _, forbidden := range []string{"[][]string", "encodeCSVForDownload", "io.Writer"} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("%s ExportCSV must not retain the complete export in memory: found %s", file, forbidden)
			}
		}
	}

	memberSource := readServiceSource(t, "member.go")
	memberExport := serviceMethodBody(t, memberSource, "ExportCSV")
	if strings.Contains(memberExport, "s.List(") || strings.Contains(memberExport, "memberAvatarURL") ||
		!strings.Contains(memberExport, "exportCSVPage") {
		t.Fatal("member export must use its database snapshot directly without generating unused avatar URLs")
	}

	controllers := []struct {
		file        string
		serviceCall string
	}{
		{file: "../controller/admin/system/user.go", serviceCall: "service.User().ExportCSV"},
		{file: "../controller/admin/member/member.go", serviceCall: "service.Member().ExportCSV"},
	}
	for _, controller := range controllers {
		source := readServiceSource(t, controller.file)
		body := serviceMethodBody(t, source, "ExportCSV")
		prepareIndex := strings.Index(body, controller.serviceCall)
		headerIndex := strings.Index(body, `Header().Set("Content-Type"`)
		copyIndex := strings.Index(body, "download.WriteResponse(")
		if prepareIndex < 0 || headerIndex < 0 || copyIndex < 0 || prepareIndex > headerIndex || headerIndex > copyIndex {
			t.Fatalf("%s must finish all database reads before setting download headers and writing response bytes", controller.file)
		}
		if strings.Contains(body, "}, r.Response.BufferWriter)") {
			t.Fatalf("%s must not pass the live HTTP response into database-backed CSV generation", controller.file)
		}
		if strings.Contains(body, "r.Response.BufferWriter") || !strings.Contains(body, "r.Response.RawWriter()") {
			t.Fatalf("%s must stream the completed temporary file through GoFrame's raw writer instead of duplicating it in the response buffer", controller.file)
		}
	}
}

func TestCSVExportsRevalidateActorSessionForEveryBoundedPage(t *testing.T) {
	modelSource := readServiceSource(t, "../model/bulk_data.go")
	for _, field := range []string{"ActorUserId", "ActorSessionVersion"} {
		if strings.Count(modelSource, field) < 2 {
			t.Fatalf("both CSV export inputs must carry the authenticated actor %s", field)
		}
	}

	controllers := []string{
		"../controller/admin/system/user.go",
		"../controller/admin/member/member.go",
	}
	for _, file := range controllers {
		source := readServiceSource(t, file)
		body := serviceMethodBody(t, source, "ExportCSV")
		for _, expected := range []string{
			"CtxKeyUserId",
			"CtxKeySessionVersion",
			"ActorUserId:",
			"ActorSessionVersion:",
		} {
			if !strings.Contains(body, expected) {
				t.Fatalf("%s must pass the authenticated actor into CSV staging, missing %s", file, expected)
			}
		}
	}

	exports := []struct {
		file       string
		pageMethod string
	}{
		{file: "user.go", pageMethod: "exportCSVPage"},
		{file: "member.go", pageMethod: "exportCSVPage"},
	}
	for _, export := range exports {
		source := readServiceSource(t, export.file)
		body := serviceMethodBody(t, source, "ExportCSV")
		if !strings.Contains(body, "s."+export.pageMethod+"(") ||
			!strings.Contains(body, "validateAdminCSVExportActor(") {
			t.Fatalf("%s ExportCSV must use guarded page reads and revalidate once more before publishing", export.file)
		}

		page := serviceMethodBody(t, source, export.pageMethod)
		if !strings.Contains(page, "WithTenantContext") || !strings.Contains(page, "listTx(ctx, tx") {
			t.Fatalf("%s %s must read each page in one bounded tenant transaction", export.file, export.pageMethod)
		}
		if strings.Count(page, "validateAdminCSVExportActorTx(") != 2 {
			t.Fatalf("%s %s must validate the actor before and after every page read", export.file, export.pageMethod)
		}
		firstCheck := strings.Index(page, "validateAdminCSVExportActorTx(")
		readPage := strings.Index(page, "listTx(ctx, tx")
		lastCheck := strings.LastIndex(page, "validateAdminCSVExportActorTx(")
		if firstCheck < 0 || readPage < firstCheck || lastCheck < readPage {
			t.Fatalf("%s %s must validate, read, then validate in that order", export.file, export.pageMethod)
		}
	}

	authoritySource := readServiceSource(t, "session_version.go")
	authority := serviceFunctionBody(t, authoritySource, "validateAdminCSVExportActorTx")
	for _, expected := range []string{"dao.AdminUser.Ctx(ctx).TX(tx)", "auth_session_version", "AccountEffectiveStatusAt"} {
		if !strings.Contains(authority, expected) {
			t.Fatalf("CSV export actor validation must verify account plus DB session authority in the page transaction, missing %s", expected)
		}
	}
	stateCheck := serviceFunctionBody(t, authoritySource, "validateAdminCSVExportActorState")
	if !strings.Contains(stateCheck, "SessionVersionsMatch") ||
		!strings.Contains(stateCheck, "accountSessionUnavailableError") {
		t.Fatal("CSV export actor validation must reject stale sessions and unavailable accounts")
	}
}

func readServiceSource(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func serviceMethodBody(t *testing.T, source, name string) string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), "service.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, declaration := range parsed.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Recv == nil || function.Name.Name != name {
			continue
		}
		return source[function.Body.Pos()-1 : function.Body.End()-1]
	}
	t.Fatalf("service method %s not found", name)
	return ""
}

func serviceFunctionBody(t *testing.T, source, name string) string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), "service.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, declaration := range parsed.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Recv != nil || function.Name.Name != name {
			continue
		}
		return source[function.Body.Pos()-1 : function.Body.End()-1]
	}
	t.Fatalf("service function %s not found", name)
	return ""
}

func assertCallOutsideFunctionLiteral(t *testing.T, source, method, callName string) {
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
				selector, ok := call.Fun.(*ast.SelectorExpr)
				if ok && selector.Sel.Name == callName {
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
