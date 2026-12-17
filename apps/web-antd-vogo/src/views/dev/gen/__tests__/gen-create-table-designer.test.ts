import { createApp, h, nextTick, ref } from 'vue';

import Antd, { message } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import CreateTableDesigner from '../modules/create-table-designer.vue';

interface DesignerExpose {
  columns: { name: string }[];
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
  'sort',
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

function tenantRow(host: HTMLElement) {
  return rows(host).find(
    (row) => row.querySelector<HTMLInputElement>('td input')?.value === 'tenant_id',
  )!;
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

  // 租户隔离字段供后端按租户隔离数据，名称、类型、主键、可空、默认值都不能改，也不能删。
  it('locks the tenant isolation column', async () => {
    const { host } = await mountDesigner();
    const cells = [...tenantRow(host).querySelectorAll('td')];
    const [name, type, comment, primary, nullable, defaultValue, actions] = cells;
    const input = (cell: Element | undefined) => cell!.querySelector<HTMLInputElement>('input')!;

    expect(input(name).disabled).toBe(true);
    expect(type!.querySelector('.ant-select-disabled')).not.toBeNull();
    expect(input(primary).disabled).toBe(true);
    expect(input(nullable).disabled).toBe(true);
    expect(input(defaultValue).disabled).toBe(true);
    // 字段说明只是注释，可以改。
    expect(input(comment).disabled).toBe(false);
    const remove = actions!.querySelector<HTMLButtonElement>('button')!;
    expect(remove.disabled).toBe(true);
    remove.click();
    await flush();
    expect(columnNames(host)).toContain('tenant_id');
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
    expect(params.columns.map((column) => column.name)).toEqual([...SHARED_COLUMNS, 'name']);
    expect(params.columns.find((column) => column.name === 'tenant_id')).toEqual({
      comment: 'dev.texts.tenantId',
      defaultValue: undefined,
      isPrimary: false,
      name: 'tenant_id',
      nullable: false,
      sqlType: 'varchar(32)',
    });
    expect(created).toHaveBeenCalledWith('shop_coupon');
  });

  it('refuses to create a table without the tenant isolation column', async () => {
    const warning = vi.spyOn(message, 'warning');
    const { designer, host } = await mountDesigner();
    designer.value!.columns = designer.value!.columns.filter(
      (column) => column.name !== 'tenant_id',
    );
    await enterTableName(host, 'shop_coupon');

    await clickButton(host, 'dev.texts.createAndImport');

    expect(warning).toHaveBeenCalledWith('dev.texts.tenantIsolationFieldIsRequired');
    expect(api.createTable).not.toHaveBeenCalled();
  });
});
