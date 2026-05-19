import { existsSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

function routePath(relativePath: string) {
  return fileURLToPath(new URL(relativePath, import.meta.url));
}

function readSource(relativePath: string) {
  return readFileSync(routePath(relativePath), "utf8");
}

describe("visual code generator mode", () => {
  it("keeps the existing generator and adds a xygo-style visual workflow", () => {
    const routeSource = readSource("../../router/routes/modules/dev.ts");
    const indexSource = readSource("../dev/gen/index.vue");
    const apiSource = readSource("../../api/dev/gen.ts");
    const visualPath = routePath("../dev/gen/visual.vue");
    const createTablePath = routePath("../dev/gen/modules/create-table-designer.vue");
    const fieldConfigPath = routePath("../dev/gen/modules/field-config-table.vue");
    const fieldLibraryPath = routePath("../dev/gen/modules/field-library.ts");
    const fieldPanelPath = routePath("../dev/gen/modules/field-property-panel.vue");
    const historyPath = routePath("../dev/gen/modules/history-list.vue");
    const previewPath = routePath("../dev/gen/modules/preview-panel.vue");

    expect(routeSource).toContain('name: "CodeGenerator"');
    expect(routeSource).toContain('path: "/dev/gen"');
    expect(routeSource).toContain("#/views/dev/gen/index.vue");
    expect(routeSource).toContain('name: "GenConfig"');
    expect(routeSource).toContain('path: "/dev/gen/config/:id"');
    expect(routeSource).toContain('name: "VisualCodeGenerator"');
    expect(routeSource).toContain('path: "/dev/gen/visual"');
    expect(routeSource).toContain("#/views/dev/gen/visual.vue");

    expect(indexSource).toContain("立即生成");
    expect(indexSource).toContain("可视化生成");
    expect(indexSource).toContain("/dev/gen/visual");

    expect(apiSource).toContain("CreateTableParams");
    expect(apiSource).toContain("createGenTableApi");
    expect(apiSource).toContain('"/admin/platform/gen/create-table"');
    expect(existsSync(visualPath)).toBe(true);

    const visualSource = readFileSync(visualPath, "utf8");
    expect(visualSource).toContain('defineOptions({ name: "VisualCodeGenerator" })');
    expect(visualSource).toContain("IconPicker");
    expect(visualSource).toContain("CreateTableDesigner");
    expect(visualSource).toContain("FieldConfigTable");
    expect(visualSource).toContain("HistoryList");
    expect(visualSource).toContain("PreviewPanel");
    expect(visualSource).toContain("sourceOptions");
    expect(visualSource).toContain("visual-shell");
    expect(visualSource).toContain("visual-step-content");
    expect(visualSource).toContain("visual-step-content--compact");
    expect(visualSource).toContain("visual-footer");
    expect(visualSource).toContain("source-card");
    expect(visualSource).toContain("max-width: 1120px");
    expect(visualSource).toContain(".visual-main-select");
    expect(visualSource).toContain("max-width: 420px");
    expect(visualSource).toContain("选择已有表");
    expect(visualSource).toContain("从零建表");
    expect(visualSource).toContain("历史记录");
    expect(visualSource).toContain("基础配置");
    expect(visualSource).toContain("字段配置");
    expect(visualSource).toContain("预览生成");
    expect(visualSource).toContain('v-model="options.menu.icon"');
    expect(visualSource).not.toContain('v-model:value="options.menu.icon"');
    expect(visualSource).toContain("previewGenCodeApi");
    expect(visualSource).toContain("executeGenCodeApi");

    expect(existsSync(createTablePath)).toBe(true);
    expect(existsSync(fieldConfigPath)).toBe(true);
    expect(existsSync(fieldLibraryPath)).toBe(true);
    expect(existsSync(fieldPanelPath)).toBe(true);
    expect(existsSync(historyPath)).toBe(true);
    expect(existsSync(previewPath)).toBe(true);

    const createTableSource = readFileSync(createTablePath, "utf8");
    expect(createTableSource).toContain("createGenTableApi");
    expect(createTableSource).toContain("getGenSchemaListApi");
    expect(createTableSource).toContain("schemaSelectOptions");
    for (const field of [
      "id",
      "tenant_id",
      "status",
      "sort",
      "remark",
      "created_by",
      "updated_by",
      "deleted_by",
      "created_at",
      "updated_at",
      "deleted_at",
    ]) {
      expect(createTableSource).toContain(`name: "${field}"`);
    }
    expect(createTableSource).toContain("<a-auto-complete");
    expect(createTableSource).toContain("create-table-designer__table");
    expect(createTableSource).not.toContain(
      'v-model:value="formState.schemaName" placeholder="shared"',
    );
    expect(createTableSource).not.toContain(':scroll="{ x:');

    const fieldConfigSource = readFileSync(fieldConfigPath, "utf8");
    expect(fieldConfigSource).toContain("字段库");
    expect(fieldConfigSource).toContain("字段列表");
    expect(fieldConfigSource).toContain("属性配置");
    expect(fieldConfigSource).toContain("draggable");

    const fieldLibrarySource = readFileSync(fieldLibraryPath, "utf8");
    expect(fieldLibrarySource).toContain(
      'createPreset("tenant_id", "租户ID", "string", "varchar(32)"',
    );
    expect(fieldLibrarySource).toContain(
      'createPreset("deleted_by", "删除人", "remoteSelect", "bigint"',
    );

    const previewSource = readFileSync(previewPath, "utf8");
    expect(previewSource).toContain("预览代码");
    expect(previewSource).toContain("执行生成");
    expect(previewSource).toContain("复制");

    const historySource = readFileSync(historyPath, "utf8");
    expect(historySource).toContain("history-list__table");
    expect(historySource).not.toContain(':scroll="{ x:');
    expect(historySource).not.toContain('fixed: "right"');
  });
});
