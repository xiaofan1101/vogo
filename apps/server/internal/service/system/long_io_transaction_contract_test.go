package system

import (
	"strings"
	"testing"

	"vogo/internal/testutil/sourcecheck"
)

func TestTenantBackupTransferLoadsRecordInIndependentShortTransaction(t *testing.T) {
	source := sourcecheck.Read(t, "../tenant/backup/tenant_backup.go")
	for _, method := range []string{"Restore", "Download"} {
		body := sourcecheck.MethodBody(t, source, method)
		if !strings.Contains(body, "loadTenantBackupRecordInShortTransaction") {
			t.Fatalf("TenantBackup.%s must close its record transaction before file or response I/O", method)
		}
	}

	helper := sourcecheck.FunctionBody(t, source, "loadTenantBackupRecordInShortTransaction")
	for _, expected := range []string{"TransactionWithOptions", "gdb.PropagationRequiresNew", "pgmodel.PublicTX(ctx, tx, dao.TenantBackupRecord)"} {
		if !strings.Contains(helper, expected) {
			t.Fatalf("backup record loader must use an explicit independent public-schema transaction, missing %s", expected)
		}
	}
	restore := sourcecheck.MethodBody(t, source, "restoreFromPath")
	readIndex := strings.Index(restore, "os.ReadFile")
	transactionIndex := strings.Index(restore, "g.DB().Transaction")
	if readIndex < 0 || transactionIndex < 0 || readIndex > transactionIndex {
		t.Fatal("backup file reading and parsing must finish before the atomic restore transaction starts")
	}
}

func TestGeneratorExecuteKeepsProcessAndFilesystemIOOutsideTenantTransactions(t *testing.T) {
	source := sourcecheck.Read(t, "../devtool/gen.go")
	execute := sourcecheck.MethodBody(t, source, "Execute")
	for _, forbidden := range []string{"dao.GenCodes.Ctx", "ensureGeneratedMenu("} {
		if strings.Contains(execute, forbidden) {
			t.Fatalf("Gen.Execute must defer database finalization to an independent short transaction; found %s", forbidden)
		}
	}
	if !strings.Contains(execute, "finalizeGenerationInNewTenantTransaction") {
		t.Fatal("Gen.Execute must finalize generated menu and status in an independent short transaction")
	}
	sourcecheck.AssertCallOutsideFunctionLiteral(t, source, "Execute", "CommandContext")
	sourcecheck.AssertCallOutsideFunctionLiteral(t, source, "Execute", "WriteFile")

	loader := sourcecheck.MethodBody(t, source, "loadGenerationData")
	if !strings.Contains(loader, "WithTenantContext") || !strings.Contains(loader, ".TX(tx)") {
		t.Fatal("generation configuration must be loaded through a bounded tenant transaction")
	}
	finalizer := sourcecheck.MethodBody(t, source, "finalizeGenerationInNewTenantTransaction")
	for _, expected := range []string{"WithNewTenantContext", "ensureGeneratedMenuTx", "dao.GenCodes.Ctx(ctx).TX(tx)"} {
		if !strings.Contains(finalizer, expected) {
			t.Fatalf("generation finalizer is missing %s", expected)
		}
	}
	ScopeInfo := sourcecheck.Read(t, "../../base/tenancy/tenant_scope.go")
	newTenantTransaction := sourcecheck.MethodBody(t, ScopeInfo, "WithNewTenantContext")
	for _, expected := range []string{"TransactionWithOptions", "gdb.PropagationRequiresNew", "SetTenantScopeTx"} {
		if !strings.Contains(newTenantTransaction, expected) {
			t.Fatalf("independent tenant finalization helper is missing %s", expected)
		}
	}
}

func TestAgentPackageReadinessStreamsTemplateHashesOutsideTenantTransactions(t *testing.T) {
	source := sourcecheck.Read(t, "../agentmanager/package.go")
	readiness := sourcecheck.MethodBody(t, source, "ConfigurationPackageReadiness")
	if !strings.Contains(readiness, "loadAgentPackageReadinessState") || !strings.Contains(readiness, "buildAgentPackageReadiness") {
		t.Fatal("package readiness must load its database snapshot before inspecting template files")
	}

	builder := sourcecheck.FunctionBody(t, source, "buildAgentPackageReadiness")
	if !strings.Contains(builder, "inspectAgentTemplateSHA256") {
		t.Fatal("package readiness must stream template hashes instead of loading every binary into memory")
	}
	for _, forbidden := range []string{"inspectAgentTemplate(ctx", "sha256.Sum256(content)"} {
		if strings.Contains(builder, forbidden) {
			t.Fatalf("package readiness must not retain template binaries in memory: found %s", forbidden)
		}
	}

	loader := sourcecheck.MethodBody(t, source, "loadAgentPackageReadinessState")
	for _, forbidden := range []string{"parseCACertificate", "DecryptWithKeyring", "parsePrivateKey"} {
		if strings.Contains(loader, forbidden) {
			t.Fatalf("CA parsing and decryption must run after the readiness snapshot transaction commits: found %s", forbidden)
		}
	}
}

func TestMonitorClosesTenantTransactionBeforeSystemAndRedisIO(t *testing.T) {
	source := sourcecheck.Read(t, "../monitor/monitor.go")
	body := sourcecheck.MethodBody(t, source, "GetServerInfo")
	transactionIndex := strings.Index(body, "WithTenantContext")
	diskIndex := strings.Index(body, "buildDiskInfo")
	redisIndex := strings.Index(body, "buildRedisInfo")
	if transactionIndex < 0 || diskIndex < 0 || redisIndex < 0 {
		t.Fatal("monitor must use a bounded tenant transaction followed by system and Redis probes")
	}
	if transactionIndex > diskIndex || transactionIndex > redisIndex {
		t.Fatal("monitor system and Redis probes must run after the tenant transaction commits")
	}

	query := sourcecheck.FunctionBody(t, source, "buildSlowRequestInfoTx")
	if !strings.Contains(query, ".TX(tx)") {
		t.Fatal("monitor database queries must bind explicitly to the bounded tenant transaction")
	}
}

func TestCSVExportsStageBoundedPagesBeforePublishingResponse(t *testing.T) {
	wrapper := sourcecheck.FunctionBody(t, sourcecheck.Read(t, "access/field_permission_export.go"), "PrepareFieldCSVDownload")
	if !strings.Contains(wrapper, "PrepareCSVDownload") || !strings.Contains(wrapper, "CheckExportFieldRefs") {
		t.Fatal("field export must preserve private staging and current authorization")
	}
	for _, file := range []string{"user/user.go", "../member/member.go"} {
		source := sourcecheck.Read(t, file)
		body := sourcecheck.MethodBody(t, source, "ExportCSV")
		for _, expected := range []string{"PrepareFieldCSVDownload", ".Flush()"} {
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

	memberSource := sourcecheck.Read(t, "../member/member.go")
	memberExport := sourcecheck.MethodBody(t, memberSource, "ExportCSV")
	if strings.Contains(memberExport, "s.List(") || strings.Contains(memberExport, "memberAvatarURL") ||
		!strings.Contains(memberExport, "ExportCSVPage") {
		t.Fatal("member export must use its database snapshot directly without generating unused avatar URLs")
	}

	for _, controller := range []string{"../../controller/admin/system/user.go", "../../controller/admin/member/member.go"} {
		if source := sourcecheck.Read(t, controller); strings.Contains(source, "ExportCSV") {
			t.Fatalf("%s must not expose a synchronous CSV response", controller)
		}
	}
	exportTask := sourcecheck.FunctionBody(t, sourcecheck.Read(t, "exporttask/export_task.go"), "buildExportTaskFile")
	for _, expected := range []string{"User().ExportCSV(ctx, input)", "Member().ExportCSV(ctx, input)"} {
		if !strings.Contains(exportTask, expected) {
			t.Fatalf("async export worker must stage the bounded CSV artifact, missing %s", expected)
		}
	}
}

func TestCSVExportsRevalidateActorSessionForEveryBoundedPage(t *testing.T) {
	modelSource := sourcecheck.Read(t, "../../model/bulk_data.go")
	for _, field := range []string{"ActorUserId", "ActorSessionVersion"} {
		if strings.Count(modelSource, field) < 2 {
			t.Fatalf("both CSV export inputs must carry the authenticated actor %s", field)
		}
	}

	createController := sourcecheck.MethodBody(t, sourcecheck.Read(t, "../../controller/admin/system/export_task.go"), "Create")
	for _, expected := range []string{"CtxKeyUserId", "CtxKeySessionVersion", "ActorUserId:", "ActorSessionVersion:"} {
		if !strings.Contains(createController, expected) {
			t.Fatalf("async export creation must preserve the authenticated actor, missing %s", expected)
		}
	}
	workerSource := sourcecheck.Read(t, "exporttask/export_task.go")
	worker := sourcecheck.FunctionBody(t, workerSource, "buildExportTaskFile") + sourcecheck.FunctionBody(t, workerSource, "memberExportInput")
	for _, expected := range []string{"ActorUserId: envelope.ActorUserId", "ActorSessionVersion: envelope.ActorSessionVersion"} {
		if strings.Count(worker, expected) != 2 {
			t.Fatalf("both async CSV export types must propagate the actor authority, missing %s", expected)
		}
	}

	exports := []struct {
		file       string
		pageMethod string
	}{
		{file: "user/user.go", pageMethod: "ExportCSVPage"},
		{file: "../member/member.go", pageMethod: "ExportCSVPage"},
	}
	for _, export := range exports {
		source := sourcecheck.Read(t, export.file)
		body := sourcecheck.MethodBody(t, source, "ExportCSV")
		if !strings.Contains(body, "s."+export.pageMethod+"(") ||
			!strings.Contains(body, "ValidateAdminCSVExportActor(") {
			t.Fatalf("%s ExportCSV must use guarded page reads and revalidate once more before publishing", export.file)
		}

		page := sourcecheck.MethodBody(t, source, export.pageMethod)
		if !strings.Contains(page, "WithTenantContext") || !strings.Contains(page, "listTx(ctx, tx") {
			t.Fatalf("%s %s must read each page in one bounded tenant transaction", export.file, export.pageMethod)
		}
		if strings.Count(page, "ValidateAdminCSVExportActorTx(") != 2 {
			t.Fatalf("%s %s must validate the actor before and after every page read", export.file, export.pageMethod)
		}
		firstCheck := strings.Index(page, "ValidateAdminCSVExportActorTx(")
		readPage := strings.Index(page, "listTx(ctx, tx")
		lastCheck := strings.LastIndex(page, "ValidateAdminCSVExportActorTx(")
		if firstCheck < 0 || readPage < firstCheck || lastCheck < readPage {
			t.Fatalf("%s %s must validate, read, then validate in that order", export.file, export.pageMethod)
		}
	}

	authoritySource := sourcecheck.Read(t, "session/session_version.go")
	authority := sourcecheck.FunctionBody(t, authoritySource, "ValidateAdminCSVExportActorTx")
	for _, expected := range []string{"dao.AdminUser.Ctx(ctx).TX(tx)", "auth_session_version", "AccountEffectiveStatusAt"} {
		if !strings.Contains(authority, expected) {
			t.Fatalf("CSV export actor validation must verify account plus DB session authority in the page transaction, missing %s", expected)
		}
	}
	stateCheck := sourcecheck.FunctionBody(t, authoritySource, "validateAdminCSVExportActorState")
	if !strings.Contains(stateCheck, "SessionVersionsMatch") ||
		!strings.Contains(stateCheck, "AccountSessionUnavailableError") {
		t.Fatal("CSV export actor validation must reject stale sessions and unavailable accounts")
	}
}
