import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

function routePath(relativePath: string) {
  return join(process.cwd(), 'apps/web-antd-vogo/src/views/__tests__', relativePath);
}

function readSource(relativePath: string) {
  return readFileSync(routePath(relativePath), 'utf8');
}

describe('visual code generator mode', () => {
  it('keeps the existing generator and adds a xygo-style visual workflow', () => {
    const routeSource = readSource('../../router/routes/modules/dev.ts');
    const indexSource = readSource('../dev/gen/index.vue');
    const apiSource = readSource('../../api/dev/gen.ts');
    const visualPath = routePath('../dev/gen/visual.vue');
    const createTablePath = routePath('../dev/gen/modules/create-table-designer.vue');
    const fieldConfigPath = routePath('../dev/gen/modules/field-config-table.vue');
    const fieldLibraryPath = routePath('../dev/gen/modules/field-library.ts');
    const fieldPanelPath = routePath('../dev/gen/modules/field-property-panel.vue');
    const historyPath = routePath('../dev/gen/modules/history-list.vue');
    const previewPath = routePath('../dev/gen/modules/preview-panel.vue');

    expect(routeSource).toContain("name: 'CodeGenerator'");
    expect(routeSource).toContain("path: '/dev/gen'");
    expect(routeSource).toContain('#/views/dev/gen/index.vue');
    expect(routeSource).toContain("name: 'GenConfig'");
    expect(routeSource).toContain("path: '/dev/gen/config/:id'");
    expect(routeSource).toContain("name: 'VisualCodeGenerator'");
    expect(routeSource).toContain("path: '/dev/gen/visual'");
    expect(routeSource).toContain('#/views/dev/gen/visual.vue');

    expect(indexSource).toContain("$t('dev.texts.generateNow')");
    expect(indexSource).toContain("$t('dev.texts.visualGenerator')");
    expect(indexSource).toContain('/dev/gen/visual');

    expect(apiSource).toContain('CreateTableParams');
    expect(apiSource).toContain('createGenTableApi');
    expect(apiSource).toContain('"/admin/platform/gen/create-table"');
    expect(existsSync(visualPath)).toBe(true);

    const visualSource = readFileSync(visualPath, 'utf8');
    expect(visualSource).toContain("defineOptions({ name: 'VisualCodeGenerator' })");
    expect(visualSource).toContain('IconPicker');
    expect(visualSource).toContain('CreateTableDesigner');
    expect(visualSource).toContain('FieldConfigTable');
    expect(visualSource).toContain('HistoryList');
    expect(visualSource).toContain('PreviewPanel');
    expect(visualSource).toContain('sourceOptions');
    expect(visualSource).toContain('visual-shell');
    expect(visualSource).toContain('visual-step-content');
    expect(visualSource).toContain('visual-step-content--compact');
    expect(visualSource).toContain('visual-footer');
    expect(visualSource).toContain('source-card');
    expect(visualSource).toContain('max-width: 1120px');
    expect(visualSource).toContain('.visual-main-select');
    expect(visualSource).toContain('max-width: 420px');
    expect(visualSource).toContain("$t('dev.texts.selectAnExistingTable2')");
    expect(visualSource).toContain("$t('dev.texts.createANewTable')");
    expect(visualSource).toContain("$t('dev.texts.history')");
    expect(visualSource).toContain("$t('dev.texts.basicConfiguration')");
    expect(visualSource).toContain("$t('dev.texts.fieldConfiguration')");
    expect(visualSource).toContain("$t('dev.texts.previewAndGenerate')");
    expect(visualSource).toContain('v-model="options.menu.icon"');
    expect(visualSource).not.toContain('v-model:value="options.menu.icon"');
    expect(visualSource).toContain('previewGenCodeApi');
    expect(visualSource).toContain('executeGenCodeApi');

    expect(existsSync(createTablePath)).toBe(true);
    expect(existsSync(fieldConfigPath)).toBe(true);
    expect(existsSync(fieldLibraryPath)).toBe(true);
    expect(existsSync(fieldPanelPath)).toBe(true);
    expect(existsSync(historyPath)).toBe(true);
    expect(existsSync(previewPath)).toBe(true);

    const createTableSource = readFileSync(createTablePath, 'utf8');
    expect(createTableSource).toContain('createGenTableApi');
    expect(createTableSource).toContain('getGenSchemaListApi');
    expect(createTableSource).toContain('schemaSelectOptions');
    for (const field of [
      'id',
      'tenant_id',
      'status',
      'sort',
      'remark',
      'created_by',
      'updated_by',
      'deleted_by',
      'created_at',
      'updated_at',
      'deleted_at',
    ]) {
      expect(createTableSource).toContain(`name: '${field}'`);
    }
    expect(createTableSource).toContain('<a-auto-complete');
    expect(createTableSource).toContain('create-table-designer__table');
    expect(createTableSource).toContain('tenantIsolationFieldCannotBeRemoved');
    expect(createTableSource).toContain('tenantIsolationFieldIsRequired');
    expect(createTableSource).toContain(':disabled="isTenantIsolationColumn(record)"');
    expect(createTableSource).toContain('locked?: boolean');
    expect(createTableSource).toContain('return column.locked === true');
    expect(createTableSource).not.toContain(`defaultValue: "'default'"`);
    expect(createTableSource).not.toContain(
      'v-model:value="formState.schemaName" placeholder="shared"',
    );
    expect(createTableSource).not.toContain(':scroll="{ x:');

    const fieldConfigSource = readFileSync(fieldConfigPath, 'utf8');
    expect(fieldConfigSource).toContain("$t('dev.texts.fieldLibrary')");
    expect(fieldConfigSource).toContain("$t('dev.texts.fieldList')");
    expect(fieldConfigSource).toContain("$t('dev.texts.propertyConfiguration')");
    expect(fieldConfigSource).toContain('draggable');

    const fieldLibrarySource = readFileSync(fieldLibraryPath, 'utf8');
    expect(fieldLibrarySource).toContain(
      "createPreset('tenant_id', $t('dev.texts.tenantId'), 'string', 'varchar(32)'",
    );
    expect(fieldLibrarySource).toContain(
      "createPreset('deleted_by', $t('dev.texts.deletedBy'), 'remoteSelect', 'bigint'",
    );

    const previewSource = readFileSync(previewPath, 'utf8');
    expect(previewSource).toContain("$t('dev.texts.previewCode')");
    expect(previewSource).toContain("$t('dev.texts.generateCode')");
    expect(previewSource).toContain("$t('dev.texts.copy')");

    const historySource = readFileSync(historyPath, 'utf8');
    expect(historySource).toContain('history-list__table');
    expect(historySource).not.toContain(':scroll="{ x:');
    expect(historySource).not.toContain('fixed: "right"');
  });

  it('keeps every developer-tool message localized and reactive', () => {
    const devSources = [
      '../dev/gen/index.vue',
      '../dev/gen/config.vue',
      '../dev/gen/visual.vue',
      '../dev/gen/modules/create-table-designer.vue',
      '../dev/gen/modules/field-config-table.vue',
      '../dev/gen/modules/field-library.ts',
      '../dev/gen/modules/field-property-panel.vue',
      '../dev/gen/modules/history-list.vue',
      '../dev/gen/modules/preview-panel.vue',
    ].map(readSource);
    const zh = JSON.parse(readSource('../../locales/langs/zh-CN/dev.json')).texts as Record<
      string,
      string
    >;
    const en = JSON.parse(readSource('../../locales/langs/en-US/dev.json')).texts as Record<
      string,
      string
    >;
    const references = new Set(
      devSources.flatMap((source) =>
        [...source.matchAll(/\$t\(\s*['"]dev\.texts\.([^'"]+)['"]/g)].map((match) => match[1]!),
      ),
    );

    expect(Object.keys(en).sort()).toEqual(Object.keys(zh).sort());
    expect([...references].sort()).toEqual(Object.keys(zh).sort());
    expect(devSources.some((source) => /[\u3400-\u9fff]/u.test(source))).toBe(false);
    expect(Object.values(en).some((message) => /[\u3400-\u9fff]/u.test(message))).toBe(false);

    expect(devSources[0]).toContain('const columns = computed');
    expect(devSources[1]).toContain('const masterColumns = computed');
    expect(devSources[2]).toContain('const sourceOptions = computed');
    expect(devSources[4]).toContain('const fieldGroups = computed');
    expect(devSources[5]).toContain('export const designTypes = computed');
    expect(devSources[6]).toContain('const queryTypeOptions = computed');
  });

  it('recomputes field-library labels when the active locale changes', async () => {
    const { i18n } = await import('@vben/locales');
    const fieldLibrary = await import('../dev/gen/modules/field-library');
    const zhDev = JSON.parse(readSource('../../locales/langs/zh-CN/dev.json')) as {
      texts: Record<string, string>;
    };
    const enDev = JSON.parse(readSource('../../locales/langs/en-US/dev.json')) as {
      texts: Record<string, string>;
    };
    const previousLocale = i18n.global.locale.value;
    const previousEn = i18n.global.getLocaleMessage('en-US');
    const previousZh = i18n.global.getLocaleMessage('zh-CN');

    try {
      i18n.global.setLocaleMessage('zh-CN', { ...previousZh, dev: zhDev });
      i18n.global.setLocaleMessage('en-US', { ...previousEn, dev: enDev });

      i18n.global.locale.value = 'zh-CN';
      expect(fieldLibrary.designTypes.value.pk?.label).toBe(zhDev.texts.primaryKey);
      expect(fieldLibrary.commonFields.value.find((field) => field.name === 'id')?.comment).toBe(
        zhDev.texts.primaryKey,
      );

      i18n.global.locale.value = 'en-US';
      expect(fieldLibrary.designTypes.value.pk?.label).toBe(enDev.texts.primaryKey);
      expect(fieldLibrary.commonFields.value.find((field) => field.name === 'id')?.comment).toBe(
        enDev.texts.primaryKey,
      );
    } finally {
      i18n.global.setLocaleMessage('en-US', previousEn);
      i18n.global.setLocaleMessage('zh-CN', previousZh);
      i18n.global.locale.value = previousLocale;
    }
  });
});
