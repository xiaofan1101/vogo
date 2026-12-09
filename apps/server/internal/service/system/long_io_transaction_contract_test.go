package system

import (
	"strings"
	"testing"

	"vogo/internal/test/sourcecheck"
)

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

	exportTask := sourcecheck.FunctionBody(t, sourcecheck.Read(t, "exporttask/export_task.go"), "buildExportTaskFile")
	for _, expected := range []string{"User().ExportCSV(ctx, input)", "Member().ExportCSV(ctx, input)"} {
		if !strings.Contains(exportTask, expected) {
			t.Fatalf("async export worker must stage the bounded CSV artifact, missing %s", expected)
		}
	}
}

func TestCSVExportsRevalidateActorSessionForEveryBoundedPage(t *testing.T) {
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
}
