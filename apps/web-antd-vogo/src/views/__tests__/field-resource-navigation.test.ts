import type { RoleApi } from '#/api/system/role';

import { readFileSync } from 'node:fs';

import { createApp, h, nextTick, reactive } from 'vue';

import { Input, Select } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import labels from '../../locales/langs/zh-CN/role-permissions.json';
import { groupFieldResources } from '../system/role/field-resource-groups';
import FieldResources from '../system/role/field-resource-navigation.vue';

vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('@vben/preferences', () => ({ preferences: { app: { locale: 'zh-CN' } } }));
vi.mock('#/locales', () => ({
  $t: (key: string) =>
    key
      .split('.')
      .slice(1)
      .reduce((value: any, part) => value?.[part], labels),
}));

/** 服务端按界面语言翻译好内置菜单标题后返回。 */
const menuTitles: Record<string, string> = JSON.parse(
  readFileSync('apps/server/internal/library/i18n/locales/zh-CN/menu.json', 'utf8'),
);
const menus = Object.entries(menuTitles)
  .filter(([key]) => key.startsWith('menu.seed.'))
  .map(
    ([key, title], index) =>
      ({
        assignable: true,
        authCode: '',
        id: String(index + 1),
        name: key.slice('menu.seed.'.length),
        path: '',
        pid: '0',
        readOnly: false,
        reason: '',
        status: 1,
        title,
        type: 2,
      }) as RoleApi.PermissionMenu,
  );

const resource = (code: string, name: string, module = code.split(':')[0]) =>
  ({
    code,
    name,
    module,
    fields: [{ code: 'email', name: '邮箱', defaultMode: 'hidden' }],
  }) as RoleApi.FieldPermissionResource;
const resources = [
  resource('system:user', '后台用户'),
  resource('system:attachment', '文件附件'),
  resource('system:cron', '定时任务'),
  resource('member:tenant-member', '会员'),
  resource('system:role', '角色'),
  resource('system:dept', '部门'),
  resource('system:menu', '菜单'),
];
const cleanup: (() => void)[] = [];
afterEach(() => cleanup.splice(0).forEach((close) => close()));

async function mountNavigation() {
  const state = reactive({ value: 'system:user', permissions: ['system:user.email:hidden'] });
  const select = vi.fn((value: string) => {
    state.value = value;
  });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({
    render: () => h(FieldResources, { resources, menus, ...state, onSelect: select }),
  });
  app.component('AInput', Input).component('ASelect', Select);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await nextTick();
  const module = (code: string) =>
    host.querySelector<HTMLButtonElement>(`[data-module="${code}"]`)!;
  const search = async (value: string) => {
    const input = host.querySelector<HTMLInputElement>(
      'input[placeholder="查找模块、资源或字段"]',
    )!;
    input.value = value;
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await nextTick();
  };
  return { host, state, select, module, search };
}

describe('field resource navigation', () => {
  it('shows menu titles in both navigators and searches titles as well as resource aliases', async () => {
    const { host, search } = await mountNavigation();
    expect(host.querySelector('[data-resource="system:dept"]')?.textContent).toContain('部门管理');
    expect(host.querySelector('.ant-select-selection-item')?.textContent).toBe('用户管理');
    await search('用户管理');
    expect(host.querySelector('[data-resource="system:user"]')?.textContent).toContain('用户管理');
    await search('后台用户');
    expect(host.querySelector('[data-resource="system:user"]')).not.toBeNull();
  });
  it('places the entire current catalog in the ten approved groups exactly once', () => {
    const catalog = JSON.parse(
      readFileSync('apps/server/internal/library/fieldpolicy/catalog.json', 'utf8'),
    );
    const groups = groupFieldResources(catalog.resources);
    expect(groups.map((group) => [group.module, group.resources.length])).toEqual([
      ['system', 8],
      ['member', 9],
      ['cms', 3],
      ['tenant', 9],
      ['config-center', 8],
      ['job-center', 7],
      ['agent-manager', 7],
      ['notification-center', 3],
      ['monitor', 9],
      ['tools', 3],
    ]);
    const codes = groups.flatMap((group) => group.resources.map((item) => item.code));
    expect(new Set(codes).size).toBe(catalog.resources.length);
  });
  it('uses the approved module ownership and order without dropping returned resources', () => {
    const result = groupFieldResources([
      ...resources,
      resource('custom:report', '新资源', 'custom'),
    ]);
    expect(result.map((group) => group.module)).toEqual([
      'system',
      'member',
      'monitor',
      'tools',
      'other',
    ]);
    expect(result[0]?.resources.map((item) => item.code)).toEqual([
      'system:dept',
      'system:menu',
      'system:role',
      'system:user',
    ]);
    expect(result.find((group) => group.module === 'monitor')?.resources[0]?.code).toBe(
      'system:cron',
    );
    expect(result.find((group) => group.module === 'tools')?.resources[0]?.code).toBe(
      'system:attachment',
    );
    expect(result.flatMap((group) => group.resources)).toHaveLength(resources.length + 1);
  });

  it('collapses modules independently while preserving the current resource and configured marker', async () => {
    const { host, module, state, select } = await mountNavigation();
    expect(module('system').getAttribute('aria-expanded')).toBe('true');
    expect(module('member').getAttribute('aria-expanded')).toBe('false');
    expect(host.querySelector('[data-resource="system:user"]')?.textContent).toContain('已配置');
    module('system').click();
    await nextTick();
    expect(host.querySelector('[data-resource="system:user"]')).toBeNull();
    expect(state.value).toBe('system:user');
    expect(select).not.toHaveBeenCalled();
    module('member').click();
    await nextTick();
    host.querySelector<HTMLButtonElement>('[data-resource="member:tenant-member"]')!.click();
    await nextTick();
    expect(state.value).toBe('member:tenant-member');
    expect(
      host.querySelector('[data-resource="member:tenant-member"]')?.getAttribute('aria-current'),
    ).toBe('true');
  });

  it('searches module, resource and field names, expands results and restores manual collapse state', async () => {
    const { host, module, search, state } = await mountNavigation();
    module('system').click();
    await nextTick();
    await search('公共与开发工具');
    expect(module('tools').getAttribute('aria-expanded')).toBe('true');
    expect(host.querySelector('[data-resource="system:attachment"]')).not.toBeNull();
    await search('后台用户');
    expect(host.querySelector('[data-resource="system:user"]')).not.toBeNull();
    await search('Email');
    expect(host.querySelectorAll('[data-resource]')).toHaveLength(resources.length);
    await search('没有这个资源');
    expect(host.querySelector('[role="status"]')?.textContent).toContain('没有匹配结果');
    expect(state.value).toBe('system:user');
    await search('');
    expect(module('system').getAttribute('aria-expanded')).toBe('false');
    expect(state.permissions).toEqual(['system:user.email:hidden']);
  });
});
