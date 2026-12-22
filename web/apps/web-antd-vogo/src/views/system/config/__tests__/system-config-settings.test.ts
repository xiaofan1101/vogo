import { createApp, defineComponent, h, nextTick } from 'vue';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import IpAccess from '../../../security/ip-access/index.vue';
import LoginPolicy from '../../../security/login-policy/index.vue';
import ConfigPage from '../index.vue';

const api = vi.hoisted(() => ({
  grants: new Set<string>(),
  save: vi.fn(),
  settings: vi.fn(),
  security: vi.fn(),
  saveSecurity: vi.fn(),
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({ hasAccessByCodes: ([code]: string[]) => api.grants.has(code!) }),
}));
// 带参数的文案把参数值附在键后面，便于断言插进文案里的地址、原因等。
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? [key, ...Object.values(params)].join(' ') : key,
  $te: () => true,
}));
vi.mock('vue-router', () => ({
  onBeforeRouteLeave: vi.fn(),
  useRoute: () => ({ name: 'ConfigManagement', query: {} }),
  useRouter: () => ({ replace: vi.fn() }),
}));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: defineComponent({
    props: { description: { default: '', type: String } },
    setup:
      (props, { slots }) =>
      () =>
        h('div', [
          h('p', { 'data-test': 'page-description' }, props.description),
          slots.default?.(),
        ]),
  }),
}));
vi.mock('#/api/core/lock-screen', () => ({ getLockScreenImagesApi: vi.fn(async () => []) }));
// 服务端返回按界面语言翻译好的分组标题和选项名称；测试数据里只写取值，这里按服务端的格式补上。
const server = vi.hoisted(() => ({
  response(data: { items: Record<string, unknown>[] }) {
    const titles: Record<string, string> = { monitor: '监控配置' };
    const items = data.items.map((item): Record<string, unknown> => ({
      remark: '',
      ...item,
      options: ((item.options ?? []) as (string | { label: string; value: string })[]).map(
        (option) =>
          typeof option === 'string' ? { label: `label:${option}`, value: option } : option,
      ),
    }));
    const groups = [...new Set(items.map((item) => item.group as string))].map((key) => ({
      key,
      title: titles[key] ?? key,
    }));
    return { ...data, groups, items };
  },
}));
vi.mock('#/api/system/config', () => ({
  getConfigSettingsApi: async () => server.response(await api.settings()),
  updateConfigSettingsApi: api.save,
  getSecuritySettingsApi: api.security,
  updateSecuritySettingsApi: api.saveSecurity,
}));
const storageApi = vi.hoisted(() => ({ list: vi.fn() }));
vi.mock('#/api/system/storage-config', () => ({ getStorageConfigListApi: storageApi.list }));

const settings = [
  {
    defaultValue: 'Vogo SaaS',
    group: 'brand',
    inherit: true,
    key: 'brand.systemName',
    kind: 'string',
    max: 0,
    min: 0,
    name: '系统名称',
    options: [],
    source: 'platform',
    value: 'Vogo SaaS',
  },
  {
    defaultValue: '120',
    group: 'auth',
    inherit: true,
    key: 'auth.accessTokenExpireMinutes',
    kind: 'number',
    max: 1440,
    min: 5,
    name: '访问令牌有效分钟数',
    options: [],
    source: 'custom',
    value: '90',
  },
  {
    defaultValue: 'false',
    group: 'auth',
    inherit: true,
    key: 'auth.singleSessionOnly',
    kind: 'boolean',
    max: 0,
    min: 0,
    name: '单账号仅保留一个会话',
    options: [],
    source: 'platform',
    value: 'true',
  },
];

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage(page = ConfigPage) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(page);
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function openGroup(title: string) {
  [...document.querySelectorAll<HTMLButtonElement>('.system-config-tab')]
    .find((tab) => tab.textContent?.trim() === title)!
    .click();
}

function saveButton() {
  return [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (button) => button.textContent?.trim() === 'system.texts.save',
  )!;
}

const NOTICE =
  'system.texts.systemConfigurationAffectsPlatformBehaviorConfirmEachSettingBeforeSaving';

/** 确认框都直接点「确定」：保存、恢复默认都要先确认。 */
function autoConfirm() {
  vi.spyOn(Modal, 'confirm').mockImplementation((config) => {
    void config.onOk?.();
    return { destroy: vi.fn(), update: vi.fn() };
  });
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  api.grants.clear();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('system config settings', () => {
  it('shows where each value comes from', async () => {
    api.security.mockResolvedValue(server.response({ items: settings.slice(1) }));
    api.grants.add('security:login-policy:list').add('security:login-policy:edit');
    await mountPage(LoginPolicy);
    const text = document.body.textContent ?? '';
    expect(text).toContain('system.texts.customized');
    expect(text).toContain('system.texts.inheritedFromPlatform');
  });

  it('does not let a tenant turn off a setting the platform requires', async () => {
    const required = { ...settings.at(-1)!, limit: 'min', platformValue: 'true' };
    api.security.mockResolvedValue(server.response({ items: [required] }));
    api.grants.add('security:login-policy:list').add('security:login-policy:edit');
    await mountPage(LoginPolicy);
    expect(document.querySelector('.ant-switch')!.classList).toContain('ant-switch-disabled');
  });

  it('shows brand settings locked by the package as read-only', async () => {
    const logo = {
      ...settings[0],
      defaultValue: '',
      key: 'brand.logo',
      kind: 'image',
      limit: '',
      locked: true,
      name: 'Logo',
      platformValue: '',
      source: 'platform',
      value: 'https://platform.example.com/logo.png',
    };
    api.settings.mockResolvedValue({ items: [logo] });
    await mountPage();
    const input = document.querySelector<HTMLInputElement>('.system-config-form input')!;
    expect(input.value).toBe('https://platform.example.com/logo.png');
    expect(input.disabled).toBe(true);
    expect(document.querySelector('[data-test="restore-setting"]')).toBeNull();
  });

  it('edits a Markdown setting next to an escaped preview', async () => {
    const agreement = {
      ...settings[0],
      defaultValue: '## 模板',
      group: 'legal',
      key: 'legal.userAgreement',
      kind: 'markdown',
      name: '用户协议',
      source: 'custom',
      value: '## 一、适用范围\n<img src=x onerror=alert(1)>',
    };
    api.settings.mockResolvedValue({ items: [agreement] });
    await mountPage();
    const textarea = document.querySelector<HTMLTextAreaElement>(
      '.system-config-markdown textarea',
    )!;
    expect(textarea.value).toBe(agreement.value);
    const preview = document.querySelector('[data-test="markdown-preview"]')!;
    expect(preview.querySelector('h2')?.textContent).toBe('一、适用范围');
    expect(preview.querySelector('h2')?.dataset.sourceLine).toBe('0');
    expect(preview.querySelector('img')).toBeNull();
    expect(preview.textContent).toContain('<img src=x onerror=alert(1)>');
    textarea.value = '更新\n\n## 新标题\n[无效链接](javascript:alert(1))';
    textarea.dispatchEvent(new Event('input', { bubbles: true }));
    await nextTick();
    expect(preview.querySelector('h2')?.textContent).toBe('新标题');
    expect(preview.querySelector('h2')?.dataset.sourceLine).toBe('2');
    expect(preview.querySelector('a')).toBeNull();
  });

  it('saves only the changed values in one request', async () => {
    api.security.mockResolvedValue(server.response({ items: settings.slice(1) }));
    api.saveSecurity.mockResolvedValue({});
    api.grants.add('security:login-policy:list').add('security:login-policy:edit');
    await mountPage(LoginPolicy);
    document.querySelector<HTMLButtonElement>('.ant-switch')!.click();
    await flush();
    autoConfirm();
    saveButton().click();
    await flush();
    expect(api.saveSecurity).toHaveBeenCalledTimes(1);
    expect(api.saveSecurity).toHaveBeenCalledWith('login-policy', {
      reset: [],
      values: { 'auth.singleSessionOnly': 'false' },
    });
  });

  it('asks for confirmation with the usage notice before saving', async () => {
    api.security.mockResolvedValue(server.response({ items: settings.slice(1) }));
    api.saveSecurity.mockResolvedValue({});
    const confirm = vi
      .spyOn(Modal, 'confirm')
      .mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    api.grants.add('security:login-policy:list').add('security:login-policy:edit');
    await mountPage(LoginPolicy);
    document.querySelector<HTMLButtonElement>('.ant-switch')!.click();
    await flush();
    saveButton().click();
    await flush();
    expect(api.saveSecurity).not.toHaveBeenCalled();
    expect(confirm).toHaveBeenCalledTimes(1);
    const config = confirm.mock.calls[0]![0];
    expect(config.title).toBe('system.texts.saveChangesConfirm');
    expect(config.content).toBe(NOTICE);

    await config.onOk?.();
    await flush();
    expect(api.saveSecurity).toHaveBeenCalledWith('login-policy', {
      reset: [],
      values: { 'auth.singleSessionOnly': 'false' },
    });
  });

  it('explains the page under its title instead of an alert above the groups', async () => {
    api.settings.mockResolvedValue({ items: settings });
    await mountPage();
    expect(document.querySelector('[data-test="page-description"]')?.textContent).toBe(NOTICE);
    expect(document.querySelector('.system-config-layout > .ant-alert')).toBeNull();
  });

  it('restores inheritance for a customized value', async () => {
    api.security.mockResolvedValue(server.response({ items: settings.slice(1) }));
    api.saveSecurity.mockResolvedValue({});
    autoConfirm();
    api.grants.add('security:login-policy:list').add('security:login-policy:edit');
    await mountPage(LoginPolicy);
    document.querySelector<HTMLButtonElement>('[data-test="restore-setting"]')!.click();
    await flush();
    expect(api.saveSecurity).toHaveBeenCalledWith('login-policy', {
      reset: ['auth.accessTokenExpireMinutes'],
      values: {},
    });
  });

  it('does not ask to restore when clicking the setting name or its source tag', async () => {
    api.security.mockResolvedValue(server.response({ items: settings.slice(1) }));
    const confirm = vi.spyOn(Modal, 'confirm');
    api.grants.add('security:login-policy:list').add('security:login-policy:edit');
    await mountPage(LoginPolicy);
    const restore = document.querySelector<HTMLButtonElement>('[data-test="restore-setting"]')!;
    // 恢复按钮放在表单项标题（label）里，点标题文字时浏览器会把点击转给它。
    const label = restore.closest<HTMLElement>('.system-config-label')!;
    label.click();
    label.querySelector<HTMLElement>('.ant-tag')!.click();
    await flush();
    expect(confirm).not.toHaveBeenCalled();
  });

  it('shows unsaved changes in the toolbar without pushing the form down', async () => {
    api.security.mockResolvedValue(server.response({ items: settings.slice(1) }));
    api.grants.add('security:login-policy:list').add('security:login-policy:edit');
    await mountPage(LoginPolicy);
    const toolbar = document.querySelector('.system-config-toolbar')!;
    expect(toolbar.textContent).not.toContain('system.texts.thereAreUnsavedChanges');

    document.querySelector<HTMLButtonElement>('.ant-switch')!.click();
    await flush();
    expect(toolbar.textContent).toContain('system.texts.thereAreUnsavedChanges');
    expect(document.querySelector('.ant-alert-warning')).toBeNull();

    [...toolbar.querySelectorAll<HTMLButtonElement>('button')]
      .find((button) => button.textContent?.trim() === 'system.texts.discardChanges')!
      .click();
    await flush();
    expect(toolbar.textContent).not.toContain('system.texts.thereAreUnsavedChanges');
  });

  it('keeps other unsaved edits when restoring one value', async () => {
    api.security.mockResolvedValue(server.response({ items: settings.slice(1) }));
    api.saveSecurity.mockResolvedValue({});
    autoConfirm();
    api.grants.add('security:login-policy:list').add('security:login-policy:edit');
    await mountPage(LoginPolicy);
    document.querySelector<HTMLButtonElement>('.ant-switch')!.click();
    await flush();
    document.querySelector<HTMLButtonElement>('[data-test="restore-setting"]')!.click();
    await flush();
    saveButton().click();
    await flush();
    expect(api.saveSecurity).toHaveBeenLastCalledWith('login-policy', {
      reset: [],
      values: { 'auth.singleSessionOnly': 'false' },
    });
  });

  it('never shows a secret and saves only a newly typed value', async () => {
    const token = {
      ...settings[0],
      defaultValue: '',
      group: 'monitor',
      inherit: false,
      key: 'monitor.metricsToken',
      kind: 'secret',
      name: '指标访问令牌',
      secretSet: true,
      source: 'custom',
      value: '',
    };
    api.settings.mockResolvedValue({ items: [token] });
    api.save.mockResolvedValue({});
    await mountPage();
    const input = document.querySelector<HTMLInputElement>('.system-config-form input')!;
    expect(input.type).toBe('password');
    expect(input.value).toBe('');
    expect(input.placeholder).toBe('system.texts.secretSetPlaceholder');
    expect(saveButton().disabled).toBe(true);
    expect(document.body.textContent).toContain('system.texts.clearSecret');

    input.value = 'n'.repeat(32);
    input.dispatchEvent(new Event('input'));
    await flush();
    autoConfirm();
    saveButton().click();
    await flush();
    expect(api.save).toHaveBeenCalledWith({
      reset: [],
      values: { 'monitor.metricsToken': 'n'.repeat(32) },
    });
  });

  it('shows the live metrics and tracing status on the monitoring tab', async () => {
    const enabled = {
      ...settings[2],
      group: 'monitor',
      inherit: false,
      key: 'monitor.metricsEnabled',
      name: '开启指标端点',
    };
    api.settings.mockResolvedValue({
      items: [settings[0], enabled],
      observability: {
        metrics: { address: '127.0.0.1:9464', error: '', running: true, tokenRequired: false },
        tracing: {
          collector: 'http://127.0.0.1:4318',
          error: '',
          lastExportError: 'connection refused',
          lastExportErrorAt: '2026-12-04T02:00:00Z',
          running: true,
          samplePercent: 10,
        },
      },
    });
    await mountPage();
    expect(document.querySelector('[data-test="observability-status"]')).toBeNull();

    openGroup('监控配置');
    await flush();
    const status = document.querySelector('[data-test="observability-status"]')!;
    expect(status.textContent).toContain('127.0.0.1:9464');
    expect(status.textContent).toContain('http://127.0.0.1:4318');
    expect(status.textContent).toContain('connection refused');
  });

  it('warns when the virus scan limit is below the upload size limit', async () => {
    const upload = (key: string, kind: string, value: string, name: string) => ({
      ...settings[0],
      defaultValue: value,
      group: 'upload',
      inherit: false,
      key,
      kind,
      name,
      source: 'custom',
      value,
    });
    api.settings.mockResolvedValue({
      items: [
        upload('upload.maxSizeMb', 'number', '200', '上传大小上限 MB'),
        upload('upload.antivirus.enabled', 'boolean', 'true', '开启上传病毒扫描'),
        upload('upload.antivirus.maxSizeMb', 'number', '100', '病毒扫描文件上限 MB'),
      ],
    });
    await mountPage();
    const warning = document.querySelector('[data-test="antivirus-size-warning"]')!;
    expect(warning.textContent).toContain('system.texts.antivirusSizeBelowUploadLimit');
    expect(warning.textContent).toContain('100');
    expect(warning.textContent).toContain('200');

    // 关闭扫描后不再提醒。
    document.querySelector<HTMLButtonElement>('.ant-switch')!.click();
    await flush();
    expect(document.querySelector('[data-test="antivirus-size-warning"]')).toBeNull();
  });

  it('picks the system timezone from a searchable list instead of typing it', async () => {
    const timezone = {
      ...settings[0],
      defaultValue: 'Asia/Shanghai',
      group: 'basic',
      inherit: false,
      key: 'system.timezone',
      kind: 'timezone',
      name: '系统时区',
      source: 'default',
      value: 'Asia/Shanghai',
    };
    api.settings.mockResolvedValue({ items: [timezone] });
    api.save.mockResolvedValue({});
    await mountPage();
    expect(document.querySelector('.system-config-form input:not([role="combobox"])')).toBeNull();
    expect(
      document.querySelector('.system-config-form .ant-select-selection-item')?.textContent,
    ).toBe('(UTC+08:00) Asia/Shanghai');

    const search = document.querySelector<HTMLInputElement>(
      '.system-config-form input[role="combobox"]',
    )!;
    search.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    search.value = 'tokyo';
    search.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    const options = [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')];
    expect(options.map((option) => option.textContent?.trim())).toEqual(['(UTC+09:00) Asia/Tokyo']);

    options[0]!.click();
    await flush();
    autoConfirm();
    saveButton().click();
    await flush();
    expect(api.save).toHaveBeenCalledWith({
      reset: [],
      values: { 'system.timezone': 'Asia/Tokyo' },
    });
  });

  it('keeps the two IP scopes independent and hides unauthorized controls', async () => {
    api.grants.add('platform:ip-blocklist:list');
    api.security.mockResolvedValue(
      server.response({
        items: [
          {
            ...settings[0],
            group: 'security',
            key: 'security.access.ipBlocklist',
            kind: 'ip-blocklist',
            name: '全局 IP 黑名单',
            value: '203.0.113.3',
            source: 'custom',
          },
        ],
      }),
    );
    await mountPage(IpAccess);
    expect(api.security).toHaveBeenCalledExactlyOnceWith('ip-blocklist');
    expect(api.settings).not.toHaveBeenCalled();
    expect(document.body.textContent).not.toContain('security.center.allowlist');
    expect(saveButton()).toBeUndefined();
    expect(document.querySelector('[data-test="restore-setting"]')).toBeNull();
    expect(
      document.querySelector<HTMLInputElement>('[data-test="ip-allowlist-address"]')?.disabled,
    ).toBe(true);
  });

  it('edits the admin sign-in IP allowlist entry by entry', async () => {
    const allowlist = {
      ...settings[0],
      defaultValue: '',
      group: 'security',
      inherit: false,
      key: 'security.login.adminIpAllowlist',
      kind: 'ip-allowlist',
      name: '后台登录 IP 白名单',
      source: 'custom',
      value: '203.0.113.0/24 # 上海办公室',
    };
    api.security.mockResolvedValue({ clientIp: '198.51.100.7', items: [allowlist] });
    api.saveSecurity.mockResolvedValue({});
    api.grants.add('security:ip-allowlist:list').add('security:ip-allowlist:edit');
    await mountPage(IpAccess);
    expect(api.security).toHaveBeenCalledExactlyOnceWith('ip-allowlist');
    const rows = () => [...document.querySelectorAll('[data-test="ip-allowlist-row"]')];
    const field = (row: Element, name: string) =>
      row.querySelector<HTMLInputElement>(`[data-test="ip-allowlist-${name}"]`)!;
    const status = () => document.querySelector('[data-test="ip-allowlist-status"]')!.textContent;
    const typeInto = async (input: HTMLInputElement, value: string) => {
      input.value = value;
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await flush();
    };

    expect(rows()).toHaveLength(1);
    expect(field(rows()[0]!, 'address').value).toBe('203.0.113.0/24');
    expect(field(rows()[0]!, 'note').value).toBe('上海办公室');
    expect(status()).toContain('system.texts.ipAllowlistCurrentMissing 198.51.100.7');

    document.querySelector<HTMLButtonElement>('[data-test="ip-allowlist-add-current"]')!.click();
    await flush();
    expect(rows()).toHaveLength(2);
    expect(field(rows()[1]!, 'address').value).toBe('198.51.100.7');
    expect(status()).toContain('system.texts.ipAllowlistCurrentIncluded 198.51.100.7');

    document.querySelector<HTMLButtonElement>('[data-test="ip-allowlist-add"]')!.click();
    await flush();
    await typeInto(field(rows()[2]!, 'address'), '10.0.0.300');
    expect(rows()[2]!.textContent).toContain('system.texts.ipAllowlistInvalidAddress');
    autoConfirm();
    saveButton().click();
    await flush();
    expect(api.saveSecurity).not.toHaveBeenCalled();

    rows()[2]!.querySelector<HTMLButtonElement>('[data-test="ip-allowlist-remove"]')!.click();
    await flush();
    await typeInto(field(rows()[1]!, 'note'), 'VPN 出口');
    saveButton().click();
    await flush();
    expect(api.saveSecurity).toHaveBeenCalledWith('ip-allowlist', {
      reset: [],
      values: {
        'security.login.adminIpAllowlist': '203.0.113.0/24 # 上海办公室\n198.51.100.7 # VPN 出口',
      },
    });
  });

  it('edits allowed upload extensions as tags and says when nothing is restricted', async () => {
    const extensions = {
      ...settings[0],
      defaultValue: '.jpg,.png,.pdf',
      group: 'upload',
      inherit: true,
      key: 'upload.allowedExt',
      kind: 'extensions',
      name: '允许文件后缀',
      source: 'custom',
      value: '.jpg,.pdf',
    };
    api.settings.mockResolvedValue({ clientIp: '', items: [extensions] });
    api.save.mockResolvedValue({});
    await mountPage();
    const tags = () =>
      [...document.querySelectorAll('.system-config-form .ant-select-selection-item')].map((tag) =>
        tag.textContent?.trim(),
      );
    expect(tags()).toEqual(['.jpg', '.pdf']);

    const search = document.querySelector<HTMLInputElement>(
      '.system-config-form input[role="combobox"]',
    )!;
    const typeText = async (text: string) => {
      search.value = text;
      search.dispatchEvent(new Event('input', { bubbles: true }));
      await flush();
    };
    search.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    // 逗号前的内容立刻成为标签（大写转小写、补上点、重复的合并），逗号后的留在输入框里。
    await typeText('DOCX, PDF, zip');
    expect(tags()).toEqual(['.jpg', '.pdf', '.docx']);
    expect(search.value).toBe('zip');
    // 回车只把输入的内容加成标签，不会切换下拉里已选的选项。
    search.dispatchEvent(
      new KeyboardEvent('keydown', { bubbles: true, key: 'Enter', keyCode: 13 }),
    );
    await flush();
    expect(tags()).toEqual(['.jpg', '.pdf', '.docx', '.zip']);
    search.dispatchEvent(
      new KeyboardEvent('keydown', { bubbles: true, key: 'Enter', keyCode: 13 }),
    );
    await flush();
    expect(tags()).toEqual(['.jpg', '.pdf', '.docx', '.zip']);

    for (const remove of document.querySelectorAll<HTMLElement>(
      '.ant-select-selection-item-remove',
    )) {
      remove.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      await flush();
    }
    expect(tags()).toEqual([]);
    expect(document.querySelector('[data-test="extensions-empty"]')?.textContent).toContain(
      'system.texts.extensionsUnrestricted',
    );
    autoConfirm();
    saveButton().click();
    await flush();
    expect(api.save).toHaveBeenCalledWith({ reset: [], values: { 'upload.allowedExt': '' } });
  });

  it('lets a tenant pick allowed extensions only from the platform list', async () => {
    const extensions = {
      ...settings[0],
      defaultValue: '.jpg,.png,.pdf',
      group: 'upload',
      inherit: true,
      key: 'upload.allowedExt',
      kind: 'extensions',
      limit: 'subset',
      name: '允许文件后缀',
      platformValue: '.jpg,.pdf',
      source: 'custom',
      value: '.jpg',
    };
    api.settings.mockResolvedValue({ clientIp: '', items: [extensions] });
    await mountPage();
    document
      .querySelector<HTMLElement>('.system-config-form .ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    const options = [...document.querySelectorAll('.ant-select-item-option')].map((option) =>
      option.textContent?.trim(),
    );
    expect(options).toEqual(['.jpg', '.pdf']);
  });

  it('chooses the operation log modules from a checklist', async () => {
    const modules = {
      ...settings[0],
      defaultValue: 'auth,user',
      group: 'audit',
      inherit: false,
      key: 'sys.log.module',
      kind: 'multi-select',
      name: '操作日志模块',
      options: ['auth', 'user', 'role'],
      source: 'custom',
      value: 'auth,role',
    };
    api.settings.mockResolvedValue({ clientIp: '', items: [modules] });
    api.save.mockResolvedValue({});
    await mountPage();
    const boxes = () => [
      ...document.querySelectorAll<HTMLInputElement>('.config-checklist input[type="checkbox"]'),
    ];
    expect(document.querySelector('.config-checklist')!.textContent).toContain('label:role');
    expect(boxes().map((box) => box.checked)).toEqual([true, false, true]);

    boxes()[1]!.click();
    await flush();
    autoConfirm();
    saveButton().click();
    await flush();
    expect(api.save).toHaveBeenLastCalledWith({
      reset: [],
      values: { 'sys.log.module': 'auth,user,role' },
    });

    document.querySelector<HTMLButtonElement>('[data-test="checklist-none"]')!.click();
    await flush();
    expect(boxes().map((box) => box.checked)).toEqual([false, false, false]);
  });

  it('chooses where tenant backups go from the enabled object storage configs', async () => {
    const location = {
      ...settings[0],
      defaultValue: '',
      group: 'export',
      inherit: false,
      key: 'export.backupStorageConfigId',
      kind: 'storage-config',
      name: '租户备份和数据导出存放位置',
      source: 'default',
      value: '',
    };
    api.settings.mockResolvedValue({ items: [location] });
    api.save.mockResolvedValue({});
    storageApi.list.mockResolvedValue({
      items: [
        { driver: 's3', id: '11', name: '备份桶', status: 1 },
        { driver: 'oss', id: '12', name: '停用的桶', status: 2 },
        { driver: 'local', id: '13', name: '本地附件', status: 1 },
      ],
    });
    await mountPage();
    document
      .querySelector<HTMLElement>('.system-config-form .ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    const options = [...document.querySelectorAll('.ant-select-item-option')].map((option) =>
      option.textContent?.trim(),
    );
    expect(options).toEqual([
      'system.texts.backupStorageLocalDirectory',
      'core.text.withNote s3 备份桶',
    ]);

    [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')][1]!.click();
    await flush();
    autoConfirm();
    saveButton().click();
    await flush();
    expect(api.save).toHaveBeenCalledWith({
      reset: [],
      values: { 'export.backupStorageConfigId': '11' },
    });
  });
});
