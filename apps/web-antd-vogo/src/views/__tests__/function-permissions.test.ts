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

async function mountPermissions() {
  const host = document.createElement('div');
  document.body.append(host);
  const state = reactive({ value: [] as string[] });
  const app = createApp({
    render: () =>
      h(FunctionPermissions, {
        menus,
        value: state.value,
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

describe('function permission rendering', () => {
  it('limits mounted page cards and retains selections across result pages', async () => {
    const { host } = await mountPermissions();
    expect(host.querySelectorAll('.function-card')).toHaveLength(10);
    host.querySelector<HTMLInputElement>('.function-card input[type="checkbox"]')!.click();
    await nextTick();
    host.querySelector<HTMLButtonElement>('.ant-pagination-next button')!.click();
    await nextTick();
    expect(host.querySelector('.function-card strong')?.textContent).toBe('page-10');
    host.querySelector<HTMLButtonElement>('.ant-pagination-prev button')!.click();
    await nextTick();
    expect(
      host.querySelector<HTMLInputElement>('.function-card input[type="checkbox"]')!.checked,
    ).toBe(true);
  });

  it('searches operations outside the rendered page and resets pagination', async () => {
    const { host } = await mountPermissions();
    const input = host.querySelector<HTMLInputElement>(
      `input[placeholder="${labels.findFunctions}"]`,
    )!;
    input.value = 'page-23:edit';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await nextTick();
    expect(host.querySelectorAll('.function-card')).toHaveLength(1);
    expect(host.querySelector('.function-card strong')?.textContent).toBe('page-23');
    input.value = '';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await nextTick();
    expect(host.querySelector('.function-card strong')?.textContent).toBe('page-0');
  });

  it('grants all selected results across pages without granting disabled pages or writes', async () => {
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
  });
});
