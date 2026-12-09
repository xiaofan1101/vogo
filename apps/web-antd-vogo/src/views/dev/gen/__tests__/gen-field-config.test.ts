import type { VisualField } from '../modules/field-library';

import { createApp, defineComponent, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import FieldConfigTable from '../modules/field-config-table.vue';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/dev/gen', () => ({ getGenColumnListApi: vi.fn() }));
vi.mock('@vben/icons', () => ({
  IconifyIcon: defineComponent({
    props: { icon: { default: '', type: String } },
    setup: (props) => () => h('i', { 'data-icon': props.icon }),
  }),
}));

const selects = {
  dictTypes: [],
  formModes: [],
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
        'onUpdate:modelValue': (value: VisualField[]) => (fields.value = value),
        selects,
        tableOptions: [],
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
      'id · bigserial · int64 / string',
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
    )!;
    expect(editable.querySelector('.ant-segmented')?.classList).toContain('ant-segmented-disabled');
  });

  it('types a remote multiple select as an array of string ids', async () => {
    const { host } = await mountFieldConfig();
    libraryChip(host, 'dev.texts.name').click();
    await flush();

    const designType = host.querySelector<HTMLElement>('.field-property-panel .ant-select')!;
    designType
      .querySelector('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    const search = designType.querySelector<HTMLInputElement>('input')!;
    search.value = 'remoteSelects';
    search.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')]
      .find((option) => option.textContent?.trim() === 'dev.texts.remoteMultipleSelect')!
      .click();
    await flush();

    expect(fieldMeta(host)).toEqual(['name · jsonb · string / string[]']);
  });

  it('drags a relation field from the library into the design area', async () => {
    const { host } = await mountFieldConfig();
    const chip = libraryChip(host, 'dev.texts.deletedBy');
    expect(chip.getAttribute('draggable')).toBe('true');

    await drag(chip, host.querySelector<HTMLElement>('.design-area')!);

    expect(fieldMeta(host)).toEqual([expect.stringMatching(/^deleted_by · bigint · /)]);
    // 远程选择字段会多出一个关联表页签，提醒配置关联表的显示字段和值字段。
    expect(
      [...host.querySelectorAll('.ant-tabs-tab-btn')].map((tab) => tab.textContent?.trim()),
    ).toEqual(['dev.texts.mainTableFields', 'dev.texts.arg0Relation']);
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
