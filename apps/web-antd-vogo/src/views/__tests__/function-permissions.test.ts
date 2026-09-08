import type { RoleApi } from '#/api/system/role';

import { createApp, h, nextTick, reactive } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import labels from '../../locales/langs/zh-CN/role-permissions.json';
import FunctionPermissions from '../system/role/function-permissions.vue';

vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('#/utils/navigation', () => ({
  localizeBuiltInMenuTitle: (item: RoleApi.PermissionMenu) => item.title,
}));
vi.mock('#/locales', () => ({
  $t: (key: string, values?: Record<string, unknown>) => {
    const value = labels[key.split('.').at(-1) as keyof typeof labels];
    return typeof value === 'string'
      ? value.replace(/\{(\w+)\}/g, (_, key) => String(values?.[key] ?? ''))
      : key;
  },
}));

function menu(id: string, pid: string, type: number, extra: Partial<RoleApi.PermissionMenu> = {}) {
  return {
    id,
    pid,
    type,
    title: id,
    name: id,
    path: `/${id}`,
    authCode: '',
    status: 1,
    assignable: true,
    reason: '',
    readOnly: false,
    ...extra,
  } satisfies RoleApi.PermissionMenu;
}
const menus: RoleApi.PermissionMenu[] = [menu('root', '0', 1)];
for (let i = 0; i < 24; i++) {
  const page = `page-${i}`;
  menus.push(
    menu(page, 'root', 2, { assignable: i !== 5, reason: i === 5 ? 'disabledMenu' : '' }),
    menu(`${page}-read`, page, 3, { authCode: `${page}:list`, readOnly: true }),
    menu(`${page}-write`, page, 3, { authCode: `${page}:edit` }),
  );
}

const cleanup: (() => void)[] = [];
afterEach(() => cleanup.splice(0).forEach((close) => close()));

async function mountPermissions(
  options: {
    disabled?: boolean;
    menus?: RoleApi.PermissionMenu[];
    value?: string[];
  } = {},
) {
  const host = document.createElement('div');
  document.body.append(host);
  const state = reactive({
    value: options.value ?? ([] as string[]),
    disabled: options.disabled ?? false,
  });
  const app = createApp({
    render: () =>
      h(FunctionPermissions, {
        menus: options.menus ?? menus,
        value: state.value,
        disabled: state.disabled,
        onChange: (ids: string[]) => {
          state.value = ids;
        },
      }),
  });
  app.use(Antd).mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await nextTick();
  const button = (label: string) =>
    [...host.querySelectorAll<HTMLButtonElement>('button')].find(
      (item) => item.textContent?.trim() === label,
    )!;
  return { host, state, button };
}

describe('function permission navigation', () => {
  const row = (host: HTMLElement, id: string) =>
    host.querySelector<HTMLElement>(`[data-menu-id="${id}"]`)!;
  const active = (host: HTMLElement) => host.querySelector<HTMLElement>('.function-page-panel')!;
  async function navigate(host: HTMLElement, id: string) {
    row(host, id).querySelector<HTMLButtonElement>('.function-menu-title')!.click();
    await nextTick();
  }
  async function selectPage(host: HTMLElement, id: string) {
    row(host, id).querySelector<HTMLInputElement>('input[type="checkbox"]')!.click();
    await nextTick();
  }
  async function search(host: HTMLElement, value: string) {
    const input = host.querySelector<HTMLInputElement>(
      `input[placeholder="${labels.findFunctions}"]`,
    )!;
    input.value = value;
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await nextTick();
  }

  it('navigates all menu pages on the left and only mounts the selected page permissions', async () => {
    const { host, state } = await mountPermissions();
    expect(host.querySelectorAll('[data-menu-id]')).toHaveLength(25);
    expect(active(host).dataset.pageId).toBe('page-0');
    expect(host.querySelectorAll('.function-actions input[type="checkbox"]')).toHaveLength(2);
    await navigate(host, 'page-23');
    expect(host.querySelectorAll('.function-page-panel')).toHaveLength(1);
    expect(active(host).dataset.pageId).toBe('page-23');
    expect(active(host).textContent).toContain('page-23:edit');
    expect(active(host).textContent).not.toContain('page-0:edit');
    expect(state.value).toEqual([]);
  });

  it('keeps nested directories and pages in the menu tree, with actions on their own page', async () => {
    const { host, state } = await mountPermissions({
      menus: [
        menu('root', '0', 1),
        menu('group', 'root', 1),
        menu('page', 'group', 2),
        menu('read', 'page', 3, { authCode: 'page:list' }),
        menu('nested', 'page', 2),
        menu('write', 'nested', 3, { authCode: 'nested:edit' }),
        menu('other', 'root', 2),
        menu('standalone', '0', 2),
      ],
    });
    expect(active(host).dataset.pageId).toBe('page');
    expect(active(host).textContent).toContain('page:list');
    expect(active(host).textContent).not.toContain('nested:edit');
    row(host, 'page').querySelector<HTMLButtonElement>('.function-menu-toggle')!.click();
    await nextTick();
    expect(
      [...host.querySelectorAll<HTMLElement>('[data-menu-id]')].map((item) => item.dataset.menuId),
    ).toEqual(['root', 'group', 'page', 'nested', 'other', 'standalone']);
    await navigate(host, 'nested');
    expect(active(host).dataset.pageId).toBe('nested');
    expect(active(host).querySelector('.function-menu-path')?.textContent).toBe(
      'root / group / page',
    );
    expect(active(host).textContent).toContain('nested:edit');
    expect(active(host).textContent).not.toContain('page:list');
    await navigate(host, 'standalone');
    expect(active(host).textContent).toContain(labels.noPageOperations);
    expect(state.value).toEqual([]);
  });

  it('retains batch targets across navigation and collapsed directories without granting them', async () => {
    const { host, state, button } = await mountPermissions();
    await selectPage(host, 'page-0');
    await navigate(host, 'page-23');
    await selectPage(host, 'page-23');
    await navigate(host, 'root');
    expect(host.querySelector('[data-menu-id="page-0"]')).toBeNull();
    expect(state.value).toEqual([]);
    await navigate(host, 'root');
    for (const id of ['page-0', 'page-23']) {
      expect(row(host, id).querySelector<HTMLInputElement>('input[type="checkbox"]')!.checked).toBe(
        true,
      );
    }
    button(labels.grantRead).click();
    await nextTick();
    expect(state.value).toEqual(['page-0', 'page-0-read', 'page-23', 'page-23-read', 'root']);
  });

  it('searches the entire catalog by action code and keeps matching menu ancestors visible', async () => {
    const { host, state, button } = await mountPermissions();
    await selectPage(host, 'page-0');
    await navigate(host, 'root');
    await search(host, 'page-23:edit');
    expect(
      [...host.querySelectorAll<HTMLElement>('[data-menu-id]')].map((item) => item.dataset.menuId),
    ).toEqual(['root', 'page-23']);
    expect(active(host).dataset.pageId).toBe('page-23');
    expect(button(labels.grantAll).disabled).toBe(true);
    expect(state.value).toEqual([]);
    await search(host, '');
    expect(active(host).dataset.pageId).toBe('page-23');
    await search(host, 'not-a-menu');
    expect(host.querySelector('.function-page-panel')).toBeNull();
    expect(host.querySelector('.resource-empty')?.textContent).toBe(labels.noResults);
  });

  it('grants all matching batch targets without granting disabled pages or write operations', async () => {
    const { host, state, button } = await mountPermissions();
    host.querySelector<HTMLInputElement>('.permission-batch input[type="checkbox"]')!.click();
    await nextTick();
    button(labels.grantRead).click();
    await nextTick();
    expect(state.value).toContain('page-23-read');
    expect(state.value).toContain('root');
    expect(state.value).not.toContain('page-5');
    expect(state.value).not.toContain('page-5-read');
    expect(state.value.some((id) => id.endsWith('-write'))).toBe(false);
    button(labels.grantAll).click();
    await nextTick();
    expect(state.value).toContain('page-23-write');
    expect(state.value).not.toContain('page-5-write');
    await navigate(host, 'page-5');
    expect(
      [...active(host).querySelectorAll<HTMLInputElement>('input[type="checkbox"]')].every(
        (input) => input.disabled,
      ),
    ).toBe(true);
  });

  it('keeps action and entry dependencies when granting or revoking the active page', async () => {
    const { host, state } = await mountPermissions({ value: ['root', 'page-1', 'page-1-read'] });
    host.querySelector<HTMLInputElement>('.function-actions input[type="checkbox"]')!.click();
    await nextTick();
    expect(state.value).toContain('page-0');
    expect(state.value).toContain('page-0-read');
    host.querySelector<HTMLInputElement>('.entry-check input[type="checkbox"]')!.click();
    await nextTick();
    expect(state.value).toEqual(['page-1', 'page-1-read', 'root']);
  });

  it('clears invisible batch targets and selects the remaining granted page after revocation', async () => {
    const { host, state, button } = await mountPermissions({ value: ['root', 'page-0', 'page-1'] });
    host.querySelector<HTMLInputElement>('.function-menu-filters input[type="checkbox"]')!.click();
    await nextTick();
    expect(host.querySelectorAll('[data-menu-id]')).toHaveLength(3);
    await selectPage(host, 'page-0');
    button(labels.revoke).click();
    await nextTick();
    expect(active(host).dataset.pageId).toBe('page-1');
    expect(host.querySelector('[data-menu-id="page-0"]')).toBeNull();
    expect(button(labels.revoke).disabled).toBe(true);
    host.querySelector<HTMLInputElement>('.entry-check input[type="checkbox"]')!.click();
    await nextTick();
    expect(host.querySelector('.function-page-panel')).toBeNull();
    expect(state.value).toEqual(['root']);
  });

  it('allows navigation while disabled without allowing batch or individual grants', async () => {
    const { host, state, button } = await mountPermissions();
    await selectPage(host, 'page-0');
    state.disabled = true;
    await nextTick();
    button(labels.grantAll).click();
    await navigate(host, 'page-23');
    active(host).querySelector<HTMLInputElement>('.entry-check input[type="checkbox"]')!.click();
    expect(button(labels.grantRead).disabled).toBe(true);
    expect(active(host).dataset.pageId).toBe('page-23');
    expect(
      [...active(host).querySelectorAll<HTMLInputElement>('input[type="checkbox"]')].every(
        (input) => input.disabled,
      ),
    ).toBe(true);
    expect(state.value).toEqual([]);
  });
});
