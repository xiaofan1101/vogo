import type { RoleApi } from '#/api/system/role';

import { createApp, h, nextTick, reactive } from 'vue';

import { Alert, Button, Checkbox, Divider, Drawer, Empty, Input, Tag } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import apiLabels from '../../locales/langs/zh-CN/api-management.json';
import roleLabels from '../../locales/langs/zh-CN/role-permissions.json';
import APIPermissions from '../system/role/api-permissions.vue';

vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('@vben/preferences', () => ({ preferences: { app: { locale: 'zh-CN' } } }));
vi.mock('#/locales', () => ({
  $t: (key: string) =>
    key
      .split('.')
      .slice(1)
      .reduce(
        (value: any, part) => value?.[part],
        key.startsWith('api-management.') ? apiLabels : roleLabels,
      ),
}));

const cleanup: (() => void)[] = [];
afterEach(() => cleanup.splice(0).forEach((close) => close()));
const api = (
  code: string,
  service: string,
  serviceName: string,
  enabled = true,
): RoleApi.OpenAPI => ({
  code,
  service,
  serviceName,
  name: code,
  nameEn: code,
  method: 'GET',
  path: `/api/v1/${code}`,
  kind: 'read',
  credential: 'api',
  registered: true,
  enabled,
});
async function mount(apis: RoleApi.OpenAPI[], value: string[] = []) {
  const state = reactive({ apis, value });
  const change = vi.fn((value: string[]) => {
    state.value = value;
  });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(APIPermissions, { ...state, onChange: change }) });
  for (const [name, component] of Object.entries({
    Alert,
    Button,
    Checkbox,
    Divider,
    Drawer,
    Empty,
    Input,
    Tag,
  }))
    app.component(`A${name}`, component);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await nextTick();
  const button = (text: string, selector = 'button') =>
    [...host.querySelectorAll<HTMLButtonElement>(selector)].find((el) =>
      el.textContent?.includes(text),
    )!;
  return { host, state, change, button };
}

describe('registered API permissions', () => {
  it('uses catalog service names, keeps grants across renames and resets a removed service filter', async () => {
    const { host, state, button } = await mount(
      [api('stock', 'warehouse', '仓储服务'), api('invoice', 'billing', '开票服务')],
      ['stock'],
    );
    expect(host.querySelector('nav')?.textContent).toContain('仓储服务');
    button('仓储服务', 'nav button').click();
    await nextTick();
    expect(host.querySelectorAll('.api-card')).toHaveLength(1);
    state.apis[0]!.serviceName = '库存接口';
    await nextTick();
    expect(host.querySelector('h2')?.textContent).toBe('库存接口');
    expect(state.value).toEqual(['stock']);
    state.apis = [api('invoice', 'billing', '开票服务')];
    await nextTick();
    expect(host.querySelector('.api-card')?.textContent).toContain('invoice');
  });

  it('does not grant disabled registrations through either individual or batch actions', async () => {
    const { host, state, button } = await mount([
      api('read', 'data', '数据服务'),
      api('paused', 'data', '数据服务', false),
    ]);
    const grants = host.querySelectorAll<HTMLButtonElement>('.api-grant');
    expect(grants[0]!.disabled).toBe(false);
    expect(grants[1]!.disabled).toBe(true);
    host.querySelector<HTMLInputElement>('.permission-batch input[type="checkbox"]')!.click();
    await nextTick();
    button('允许调用', '.batch-actions button').click();
    await nextTick();
    expect(state.value).toEqual(['read']);
  });

  it('allows removing stale grants without losing current grants', async () => {
    const { host, state } = await mount(
      [api('read', 'data', '数据服务')],
      ['unregistered', 'read'],
    );
    expect(host.querySelector('.ant-alert')?.textContent).toContain(apiLabels.staleGrants);
    host.querySelector<HTMLButtonElement>('.ant-alert button')!.click();
    await nextTick();
    expect(state.value).toEqual(['read']);
    expect(host.querySelector('.ant-alert')).toBeNull();
  });
});
