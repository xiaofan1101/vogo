import type { VisualField } from '../modules/field-library';

import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import FieldConfigTable from '../modules/field-config-table.vue';
import { tableColumnToField } from '../modules/field-mapping';

function field(name: string, sqlType: string) {
  return tableColumnToField({
    name,
    sqlType,
    type: sqlType,
    goType: '',
    tsType: '',
    length: 0,
    index: '',
    comment: name,
    isPrimary: name === 'id' || name === 'tenant_id',
    isNullable: false,
  });
}

vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/icons', () => ({
  IconifyIcon: ({ icon }: { icon?: string }) => h('i', { 'data-icon': icon }),
}));

const selects = {
  dictTypes: [],
  formModes: [{ value: 'ReferenceMultiple', label: 'References' }],
  formRoles: [],
  genTypes: [],
  queryWheres: [],
  refTables: [],
  tableAligns: [],
};

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountFieldConfig(initial: VisualField[] = []) {
  const host = document.createElement('div');
  document.body.append(host);
  const fields = ref<VisualField[]>(initial);
  const app = createApp({
    render: () =>
      h(FieldConfigTable, {
        modelValue: fields.value,
        tableName: 'shop_order',
        schemaFields: [
          ...['id', 'parent_id', 'created_by', 'deleted_by'].map((name) => field(name, 'bigint')),
          field('tenant_id', 'varchar(32)'),
          field('name', 'varchar(128)'),
          field('title', 'varchar(255)'),
          ...initial,
        ],
        'onUpdate:modelValue': (value: VisualField[]) => (fields.value = value),
        selects,
      }),
  });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return { fields, host };
}

function libraryChip(host: HTMLElement, label: string) {
  const chip = [...host.querySelectorAll<HTMLElement>('.field-library__chip')].find(
    (item) => item.textContent?.trim() === label,
  );
  if (!chip) throw new Error(`missing library field ${label}`);
  return chip;
}

function fieldMeta(host: HTMLElement) {
  return [...host.querySelectorAll('.field-card__meta')].map((meta) => meta.textContent?.trim());
}

async function drag(source: HTMLElement, target: HTMLElement) {
  source.dispatchEvent(new Event('dragstart', { bubbles: true }));
  target.dispatchEvent(new Event('drop', { bubbles: true, cancelable: true }));
  await flush();
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
});

describe('visual generator field configuration', () => {
  it('displays both switch values without changing their boolean defaults', async () => {
    const { fields, host } = await mountFieldConfig([field('enabled', 'boolean')]);
    const items = [...host.querySelectorAll('.field-property-panel .ant-form-item')];
    const valueFor = (label: string) =>
      items
        .find((item) => item.querySelector('label')?.textContent?.trim() === label)
        ?.querySelector('input')?.value;

    expect(valueFor('dev.texts.onValue')).toBe('true');
    expect(valueFor('dev.texts.offValue')).toBe('false');
    expect(fields.value[0]?.props).toMatchObject({
      'checked-value': true,
      'unchecked-value': false,
    });
  });

  it('adds the tenant field from the library with its isolation column type', async () => {
    const { host } = await mountFieldConfig();

    libraryChip(host, 'dev.texts.tenantId').click();
    await flush();

    expect(fieldMeta(host)).toEqual(['tenant_id · varchar(32) · string / string']);
  });

  it('types snowflake id fields from the library as TypeScript strings', async () => {
    const { host } = await mountFieldConfig();

    for (const label of ['dev.texts.primaryKey', 'dev.texts.parentId', 'dev.texts.createdBy']) {
      libraryChip(host, label).click();
      await flush();
    }

    // 雪花 ID 超过 2^53，前端用 number 会丢精度，主键和关联 ID 一律用字符串。
    expect(fieldMeta(host)).toEqual([
      'id · bigint · int64 / string',
      'parent_id · bigint · int64 / string',
      'created_by · bigint · int64 / string',
    ]);
  });

  it('keeps the primary key out of the edit form', async () => {
    const { host } = await mountFieldConfig();

    libraryChip(host, 'dev.texts.primaryKey').click();
    await flush();

    // 生成时主键永远不进编辑表单，属性面板里也不能把它设成可编辑。
    const editable = [
      ...host.querySelectorAll<HTMLElement>('.field-property-panel .ant-form-item'),
    ].find(
      (item) =>
        item.querySelector('.ant-form-item-label')?.textContent?.trim() === 'dev.texts.edit2',
    );
    expect(editable).toBeUndefined();
  });

  it('locks the actual column metadata including its primary key flag', async () => {
    const { host } = await mountFieldConfig([field('title', 'varchar(255)')]);
    const formItem = (key: string) =>
      [...host.querySelectorAll('.field-property-panel .ant-form-item')].find(
        (item) => item.querySelector('label')?.textContent === `dev.texts.${key}`,
      )!;
    for (const key of ['goType', 'databaseType', 'typescriptType', 'fieldName']) {
      expect(formItem(key).querySelector('input')?.readOnly).toBe(true);
    }
    expect(formItem('primaryKey').querySelector('.ant-segmented-disabled')).not.toBeNull();
  });

  it('enables contains-any queries and requires a parent when switching JSON to multiple references', async () => {
    const { host } = await mountFieldConfig([field('name', 'jsonb')]);

    const designType = host.querySelector<HTMLElement>('.field-property-panel .ant-select')!;
    designType
      .querySelector('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    const search = designType.querySelector<HTMLInputElement>('input')!;
    search.value = 'References';
    search.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')]
      .find((option) => option.textContent?.trim() === 'References')!
      .click();
    await flush();

    expect(fieldMeta(host)).toEqual(['name · jsonb · []string / string[]']);
    const query = [...host.querySelectorAll('.field-property-panel .ant-form-item')].find(
      (item) => item.querySelector('label')?.textContent === 'dev.texts.search',
    );
    expect(query?.querySelector('input')?.disabled).toBe(false);
    expect(host.querySelector('[data-test=ref-table]')).not.toBeNull();
  });

  it('drags an audit field without turning it into a relation', async () => {
    const { host } = await mountFieldConfig();
    const chip = libraryChip(host, 'dev.texts.deletedBy');
    expect(chip.getAttribute('draggable')).toBe('true');

    await drag(chip, host.querySelector<HTMLElement>('.design-area')!);

    expect(fieldMeta(host)).toEqual([expect.stringMatching(/^deleted_by · bigint · /)]);
    expect(
      [...host.querySelectorAll('.ant-tabs-tab-btn')].map((tab) => tab.textContent?.trim()),
    ).toEqual(['dev.texts.mainTableFields']);
  });

  it('reorders fields by dragging one card onto another', async () => {
    const { fields, host } = await mountFieldConfig();
    libraryChip(host, 'dev.texts.name').click();
    await flush();
    libraryChip(host, 'dev.texts.title').click();
    await flush();
    const cards = [...host.querySelectorAll<HTMLElement>('.field-card')];
    expect(cards.map((card) => card.getAttribute('draggable'))).toEqual(['true', 'true']);

    await drag(cards[1]!, cards[0]!);

    expect(fields.value.map((field) => field.name)).toEqual(['title', 'name']);
  });
});
