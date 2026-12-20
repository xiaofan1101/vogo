import { createApp, h, nextTick, ref } from 'vue';

import Antd, { message } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import CreateTableDesigner from '../modules/create-table-designer.vue';

interface DesignerExpose {
  columns: { name: string; sqlType: string }[];
}

const api = vi.hoisted(() => ({ createTable: vi.fn() }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/api/dev/gen', () => ({ createGenTableApi: api.createTable }));

const SHARED_COLUMNS = [
  'id',
  'tenant_id',
  'status',
  'remark',
  'created_by',
  'updated_by',
  'deleted_by',
  'created_at',
  'updated_at',
  'deleted_at',
];

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountDesigner() {
  const host = document.createElement('div');
  document.body.append(host);
  const designer = ref<DesignerExpose>();
  const created = vi.fn();
  const app = createApp({
    render: () => h(CreateTableDesigner, { onCreated: created, ref: designer }),
  });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return { created, designer, host };
}

function rows(host: HTMLElement) {
  return [...host.querySelectorAll<HTMLElement>('tr.ant-table-row')];
}

function columnNames(host: HTMLElement) {
  return rows(host).map((row) => row.querySelector<HTMLInputElement>('td input')?.value);
}

async function clickButton(root: ParentNode, text: string) {
  [...root.querySelectorAll<HTMLButtonElement>('button')]
    .find((button) => button.textContent?.trim() === text)!
    .click();
  await flush();
}

async function enterTableName(host: HTMLElement, value: string) {
  const input = host.querySelector<HTMLInputElement>('[data-field="tableName"] input')!;
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('create table designer', () => {
  it('starts with the shared columns and fits the table without horizontal scrolling', async () => {
    const { host } = await mountDesigner();

    expect(columnNames(host)).toEqual([...SHARED_COLUMNS, 'name']);
    expect(host.querySelector('.create-table-designer__table')).not.toBeNull();
    expect(host.querySelector('.ant-table-scroll-horizontal')).toBeNull();
  });

  it('keeps focus while typing a column name and avoids reusing a name on add', async () => {
    const { host } = await mountDesigner();
    const input = rows(host).at(-1)!.querySelector<HTMLInputElement>('td input')!;
    input.focus();
    input.value = 'field_12';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    expect(document.activeElement).toBe(input);
    await clickButton(host, 'dev.texts.addField');
    expect(columnNames(host).slice(-2)).toEqual(['field_12', 'field_13']);
  });

  it('does not add an existing common or sort column again with surrounding spaces', async () => {
    const { designer, host } = await mountDesigner();
    designer.value!.columns.find((column) => column.name === 'remark')!.name = ' remark ';
    await clickButton(host, 'dev.texts.addCommonFields');
    await clickButton(host, 'dev.texts.sortOrder');
    designer.value!.columns.at(-1)!.name = ' sort ';
    await flush();
    await clickButton(host, 'dev.texts.sortOrder');
    await enterTableName(host, 'shop_order');
    api.createTable.mockResolvedValue({ tableName: 'shop_order' });
    await clickButton(host, 'dev.texts.createAndImport');
    const columns = api.createTable.mock.lastCall?.[0].columns;
    expect(columns).toHaveLength(SHARED_COLUMNS.length + 2);
    expect(columns.at(-1)).toMatchObject({
      name: 'sort',
      sqlType: 'integer',
      nullable: false,
      defaultValue: '0',
    });
  });

  it('locks the composite primary key and every standard field, leaving business fields editable', async () => {
    const { host } = await mountDesigner();
    for (const row of rows(host)) {
      const cells = [...row.querySelectorAll('td')];
      const input = (i: number) => cells[i]!.querySelector<HTMLInputElement>('input')!;
      const name = input(0).value;
      const locked = !['name', 'remark', 'status'].includes(name);
      expect(input(3).disabled).toBe(true);
      expect(input(3).checked).toBe(['id', 'tenant_id'].includes(name));
      expect(input(0).disabled).toBe(locked);
      expect(Boolean(cells[1]!.querySelector('.ant-select-disabled'))).toBe(locked);
      for (const i of [2, 4, 5]) expect(input(i).disabled).toBe(locked);
      expect(cells[6]!.querySelector<HTMLButtonElement>('button')!.disabled).toBe(locked);
    }
  });

  it('rejects invalid identifiers and columns which map to the same generated property', async () => {
    const { designer, host } = await mountDesigner();
    api.createTable.mockResolvedValue({ tableName: 'demo' });
    for (const invalid of ['Shop', '_draft', 'a'.repeat(47)]) {
      await enterTableName(host, invalid);
      await clickButton(host, 'dev.texts.createAndImport');
      expect(api.createTable).not.toHaveBeenCalled();
    }
    await enterTableName(host, 'demo');
    for (const invalid of ['_draft', 'Title', 'a'.repeat(64), 'created__at']) {
      designer.value!.columns.at(-1)!.name = invalid;
      await clickButton(host, 'dev.texts.createAndImport');
      expect(api.createTable).not.toHaveBeenCalled();
    }
  });

  it('creates the table with the tenant isolation column and reports the new table', async () => {
    api.createTable.mockResolvedValue({ tableName: 'shop_coupon' });
    const { created, host } = await mountDesigner();

    await enterTableName(host, 'shop_coupon');
    await clickButton(host, 'dev.texts.createAndImport');

    const params = api.createTable.mock.lastCall![0] as {
      columns: { name: string }[];
      tableName: string;
    };
    expect(params.tableName).toBe('shop_coupon');
    expect(params.columns.filter((col) => 'isPrimary' in col && col.isPrimary)).toEqual([
      expect.objectContaining({ name: 'id', sqlType: 'bigint', nullable: false }),
    ]);
    expect(params.columns.map((column) => column.name)).toEqual([...SHARED_COLUMNS, 'name']);
    expect(params.columns.find((column) => column.name === 'tenant_id')).toEqual({
      comment: 'dev.texts.tenantId',
      defaultValue: undefined,
      isPrimary: false,
      name: 'tenant_id',
      nullable: false,
      sqlType: 'varchar(32)',
    });
    expect(created).toHaveBeenCalledWith('shop_coupon', '');
  });

  it('requests a GIN index for multi-value jsonb and leaves ordinary JSON alone', async () => {
    api.createTable.mockResolvedValue({ tableName: 'shop_gallery' });
    const { designer, host } = await mountDesigner();
    await enterTableName(host, 'shop_gallery');
    const columns = designer.value!.columns;
    columns.at(-1)!.sqlType = 'jsonb';
    await clickButton(host, 'dev.texts.addField');
    columns.at(-1)!.sqlType = 'jsonb-multi';
    await flush();
    expect(rows(host).at(-1)!.textContent).toContain('dev.texts.multiValueJson');
    await clickButton(host, 'dev.texts.createAndImport');
    expect(api.createTable.mock.lastCall![0].columns.slice(-2)).toMatchObject([
      { isMultiValue: undefined, sqlType: 'jsonb' },
      { isMultiValue: true, sqlType: 'jsonb' },
    ]);
  });

  it('rejects a text field that would shadow the manual order input', async () => {
    const warning = vi.spyOn(message, 'warning');
    const { designer, host } = await mountDesigner();
    designer.value!.columns.at(-1)!.name = 'sort';
    await enterTableName(host, 'shop_coupon');
    await clickButton(host, 'dev.texts.createAndImport');
    expect(warning).toHaveBeenCalledWith('dev.texts.controlInvalid');
    expect(api.createTable).not.toHaveBeenCalled();
  });

  it('refuses to create a table without the tenant isolation column', async () => {
    const warning = vi.spyOn(message, 'warning');
    const { designer, host } = await mountDesigner();
    designer.value!.columns = designer.value!.columns.filter(
      (column) => column.name !== 'tenant_id',
    );
    await enterTableName(host, 'shop_coupon');

    await clickButton(host, 'dev.texts.createAndImport');

    expect(warning).toHaveBeenCalledWith('dev.texts.standardColumnRequired');
    expect(api.createTable).not.toHaveBeenCalled();
  });
});
