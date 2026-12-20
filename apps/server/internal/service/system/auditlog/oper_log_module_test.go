package auditlog

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
)

// 操作日志的模块下拉框要列出全部模块：可配置是否记录查看操作的模块，加上始终记录的已删除数据和通知中心；
// 每个模块按查看人的语言显示名称，不显示路由原文。
func TestOperationLogModuleOptionsListEveryModuleByName(t *testing.T) {
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})

	options := OperationLogModuleOptions(ctx)

	want := append(append([]string{}, systemconfig.OperationLogModules...), systemconfig.AlwaysAuditedOperationLogModules...)
	if len(options) != len(want) {
		t.Fatalf("options = %d, want every module (%d)", len(options), len(want))
	}
	seen := map[string]bool{}
	for index, option := range options {
		if option.Value != want[index] {
			t.Fatalf("option %d = %q, want %q in menu order", index, option.Value, want[index])
		}
		if seen[option.Value] {
			t.Fatalf("module %q listed twice", option.Value)
		}
		seen[option.Value] = true
		if label := i18n.Text(i18n.EnUS, operationLogModulePrefix+option.Value, nil); option.Label != label || label == operationLogModulePrefix+option.Value {
			t.Fatalf("module %q label = %q, want its English name %q", option.Value, option.Label, label)
		}
	}
	for _, module := range []string{"deleted-data", "notification-center"} {
		if !seen[module] {
			t.Fatalf("always-audited module %q is missing", module)
		}
	}
}

// 模块只能从列表里选；不认识的模块直接报错，不当成「没有记录」。
func TestOperationLogListRejectsUnknownModule(t *testing.T) {
	_, err := NewOperLogService().List(context.Background(), &model.OperLogListInput{Page: 1, PageSize: 10, Module: "no-such-module"})

	message, ok := inputerror.Message(err)
	if !ok || message.Key != "monitor.oper_module_invalid" {
		t.Fatalf("err = %v, want monitor.oper_module_invalid", err)
	}
}

// 业务交给操作日志的每种操作对象类型都要有名称：日志列表按查看人的语言显示类型名，没有登记时只能显示编码。
func TestEveryOperationLogTargetTypeHasAName(t *testing.T) {
	pattern := regexp.MustCompile(`operlog\.Record\(ctx, "([a-z_]+)"`)
	types := map[string]bool{}
	err := filepath.WalkDir("../../..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, match := range pattern.FindAllStringSubmatch(string(source), -1) {
			types[match[1]] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(types) < 10 {
		t.Fatalf("found only %d target types, the source scan is broken: %v", len(types), types)
	}
	for targetType := range types {
		if !i18n.Has(operationLogTargetPrefix + targetType) {
			t.Errorf("operation log target type %q has no name (%s%s)", targetType, operationLogTargetPrefix, targetType)
		}
	}
}

// 操作日志标题里的动作取接口路径的最后一段：每个后台接口的动作都要有中英文名称，不能显示成路由原文。
func TestEveryAdminRouteActionHasAName(t *testing.T) {
	raw, err := os.ReadFile("../../../router/admin-openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	actions := map[string]bool{}
	for path := range spec.Paths {
		_, route, ok := strings.Cut(path, "/admin/")
		if !ok {
			continue
		}
		segments := strings.Split(strings.Trim(route, "/"), "/")
		actions[segments[len(segments)-1]] = true
	}
	if len(actions) < 100 {
		t.Fatalf("found only %d actions, the route scan is broken", len(actions))
	}
	for action := range actions {
		for _, lang := range i18n.Languages {
			if label := i18n.Text(lang, operationLogActionPrefix+action, nil); label == operationLogActionPrefix+action || label == "" {
				t.Errorf("route action %q has no %s name", action, lang)
			}
		}
	}
}

// 大文件分片上传对用户来说就是一次上传：开始分片上传（chunk/begin）的日志标题与普通上传一致，不另起名字。
func TestChunkUploadLogTitleMatchesPlainUpload(t *testing.T) {
	for _, language := range []string{"zh-CN", "en-US"} {
		ctx := bizctx.WithValues(context.Background(), bizctx.Values{Language: language})
		chunk, plain := i18n.T(ctx, operationLogActionPrefix+"begin", nil), i18n.T(ctx, operationLogActionPrefix+"upload", nil)
		if chunk != plain {
			t.Errorf("%s: chunked upload is logged as %q, plain upload as %q", language, chunk, plain)
		}
	}
}
