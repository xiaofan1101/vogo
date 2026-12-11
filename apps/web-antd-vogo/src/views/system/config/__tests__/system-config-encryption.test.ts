import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import ConfigPage from '../index.vue';

const mocks = vi.hoisted(() => ({
  codes: ['system:encryption:list', 'system:encryption:manage'],
  generate: vi.fn(),
  leaveGuard: undefined as
    | ((to: unknown, from: unknown, next: (value?: boolean) => void) => void)
    | undefined,
  removeHistory: vi.fn(),
  rewrap: vi.fn(),
  save: vi.fn(),
  saveSettings: vi.fn(),
  settings: vi.fn(),
  status: vi.fn(),
  tenantId: 'default',
}));
// 地址要能在挂载后改变（顶栏「去配置」在系统配置页上点击），用响应式对象模拟当前路由。
const router = vi.hoisted(() => ({
  route: undefined as unknown as { name: string; query: Record<string, unknown> },
}));
vi.mock('vue-router', async () => {
  const { reactive } = await import('vue');
  router.route = reactive({ name: 'ConfigManagement', query: {} });
  return {
    onBeforeRouteLeave: (guard: typeof mocks.leaveGuard) => {
      mocks.leaveGuard = guard;
    },
    useRoute: () => router.route,
    // 点左侧分组时页面用 replace 把分组写进地址；这里直接改模拟的当前路由。
    useRouter: () => ({
      replace: async (to: { query: Record<string, unknown> }) => {
        router.route.query = to.query;
      },
    }),
  };
});
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
  $te: () => true,
}));
vi.mock('#/api/request', () => ({ requestClient: {} }));
vi.mock('@vben/preferences', () => ({ preferences: { app: { locale: 'zh-CN' } } }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => mocks.codes.includes(code)),
  }),
}));
vi.mock('@vben/stores', () => ({
  useAccessStore: () => ({ accessToken: '' }),
  useUserStore: () => ({ userInfo: { tenantId: mocks.tenantId } }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.extra?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/api/core/lock-screen', () => ({ getLockScreenImagesApi: vi.fn(async () => []) }));
vi.mock('#/api/system/storage-config', () => ({ getStorageConfigListApi: vi.fn() }));
vi.mock('#/api/system/config', () => ({
  getConfigSettingsApi: mocks.settings,
  saveConfigSettingsApi: mocks.saveSettings,
}));
vi.mock('#/api/system/encryption', () => ({
  generateLocalMasterKeyApi: mocks.generate,
  getEncryptionStatusApi: mocks.status,
  removeEncryptionHistoryApi: mocks.removeHistory,
  saveEncryptionApi: mocks.save,
  startEncryptionRewrapApi: mocks.rewrap,
}));

const LOCAL_A = 'aaaaaaaaaaaaaaaa';
const LOCAL_B = 'bbbbbbbbbbbbbbbb';
const LOCAL_C = 'cccccccccccccccc';
const LOCAL_B_FILE = `${LOCAL_B}-20261207T002159Z.key`;
const ENCRYPTION_TITLE = 'system.encryption.title';
const BRAND_TITLE = '品牌';
const AUTH_TITLE = '登录授权';
const cleanup: (() => void)[] = [];

/** 系统配置页的配置项：「品牌」「登录授权」两个分组，用来和加密主密钥分组来回切换。 */
function configSettings() {
  return {
    clientIp: '',
    groups: [
      { key: 'brand', title: BRAND_TITLE },
      { key: 'auth', title: AUTH_TITLE },
    ],
    items: [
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
        remark: '',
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
        remark: '',
        source: 'platform',
        value: '120',
      },
    ],
  };
}

function masterKey(overrides: Record<string, unknown> = {}) {
  return {
    addedAt: '2026-12-01T08:00:00Z',
    endpoint: '',
    fingerprint: '',
    keyId: 'arn:aws:kms:us-east-1:123456789012:key/k1',
    keyVersion: '',
    mode: 'kms',
    provider: 'aws',
    ref: 'aws:us-east-1:arn:aws:kms:us-east-1:123456789012:key/k1',
    region: 'us-east-1',
    retiredAt: '',
    ...overrides,
  };
}

function localKey(fingerprint: string, overrides: Record<string, unknown> = {}) {
  return masterKey({
    fingerprint,
    keyId: '',
    mode: 'local',
    provider: '',
    ref: `local:${fingerprint}`,
    region: '',
    ...overrides,
  });
}

/** 本服务器持有的三把本地主密钥：A 最早，B 是刚生成的，C 没有生成时间（接口给空值时页面按「生成时间未知」显示）。 */
function heldKeys() {
  return [
    { fingerprint: LOCAL_C, generatedAt: '' },
    { fingerprint: LOCAL_A, generatedAt: '2026-12-01T07:00:00Z' },
    { fingerprint: LOCAL_B, generatedAt: '2026-12-07T00:21:59Z' },
  ];
}

/** 开发环境生成、已写进本服务器主密钥目录的主密钥。 */
function savedGeneratedKey() {
  return {
    dir: '/dev/server/vogo/master-keys',
    fileName: LOCAL_B_FILE,
    fingerprint: LOCAL_B,
    key: 'generated-key',
    saved: true,
  };
}

function status(overrides: Record<string, unknown> = {}) {
  return {
    cacheExtendSeconds: 60,
    cacheInitialSeconds: 600,
    cacheMaxAgeSeconds: 259_200,
    cacheMaxEntries: 10_000,
    configured: true,
    current: masterKey(),
    history: [],
    localKeys: [{ fingerprint: LOCAL_A, generatedAt: '2026-12-01T07:00:00Z' }],
    localKeyDir: '/srv/vogo/master-keys',
    maxUses: 100_000_000,
    nodes: [],
    reuseSeconds: 86_400,
    rewrap: null,
    signingKeyState: 'ok',
    ...overrides,
  };
}

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

/** 假定时器下推进事件循环：setTimeout 被接管后不能再用 flush。 */
async function flushFakeTimers() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await vi.advanceTimersByTimeAsync(0);
  }
}

interface MountOptions {
  group?: string;
  settle?: () => Promise<void>;
}

/** 不传参数时直接打开加密主密钥分组；传 {} 表示地址里不带分组。 */
const DEFAULT_MOUNT_OPTIONS: MountOptions = { group: 'encryption' };

/** 打开系统配置页；group 是地址里的 ?group=，默认直接打开加密主密钥分组。 */
async function mountPage(options: MountOptions = DEFAULT_MOUNT_OPTIONS) {
  router.route.query = options.group ? { group: options.group } : {};
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(ConfigPage) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  let mounted = true;
  const dispose = () => {
    if (!mounted) return;
    mounted = false;
    app.unmount();
    host.remove();
  };
  cleanup.push(dispose);
  await (options.settle ?? flush)();
  return dispose;
}

function query(selector: string) {
  return document.querySelector<HTMLElement>(selector);
}

function settingInput() {
  return document.querySelector<HTMLInputElement>('.system-config-form input')!;
}

function groupTabs() {
  return [...document.querySelectorAll<HTMLButtonElement>('.system-config-tab')];
}

function groupTitles() {
  return groupTabs().map((tab) => tab.textContent?.trim());
}

async function openGroup(title: string) {
  groupTabs()
    .find((tab) => tab.textContent?.trim() === title)!
    .click();
  await flush();
}

function activeGroupTitle() {
  return query('.system-config-group-title')?.textContent?.trim();
}

function buttonByText(text: string) {
  return [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (button) => button.textContent?.trim() === text,
  );
}

function testInput(name: string, root: ParentNode = document) {
  return root.querySelector<HTMLInputElement>(
    `[data-test="${name}"] input, input[data-test="${name}"]`,
  )!;
}

async function typeInto(input: HTMLInputElement, value: string) {
  input.value = value;
  input.dispatchEvent(new Event('input'));
  await flush();
}

function openModal() {
  return [...document.querySelectorAll<HTMLElement>('.ant-modal-wrap')].find(
    (wrap) => wrap.style.display !== 'none',
  )!;
}

async function confirmModal() {
  openModal().querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
  await flush();
}

async function saveWithPassword(password: string, code = '') {
  query('[data-test="encryption-save"]')!.click();
  await flush();
  await typeInto(testInput('encryption-verify-password', openModal()), password);
  if (code) await typeInto(testInput('encryption-verify-code', openModal()), code);
  await confirmModal();
}

beforeEach(() => {
  mocks.codes = ['system:encryption:list', 'system:encryption:manage'];
  mocks.tenantId = 'default';
  mocks.leaveGuard = undefined;
  mocks.settings.mockImplementation(async () => configSettings());
  mocks.status.mockResolvedValue(status());
  mocks.save.mockResolvedValue({});
  mocks.removeHistory.mockResolvedValue({});
});
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('encryption master key group in the system config page', () => {
  it('appends the group last for platform users who can view the master key', async () => {
    await mountPage({});

    expect(groupTitles()).toEqual([BRAND_TITLE, AUTH_TITLE, ENCRYPTION_TITLE]);
    expect(activeGroupTitle()).toBe(BRAND_TITLE);
    expect(query('[data-test="encryption-panel"]')).toBeNull();
    expect(mocks.status).not.toHaveBeenCalled();
  });

  it('is not offered to tenant users', async () => {
    mocks.tenantId = 'acme';

    await mountPage();

    expect(groupTitles()).toEqual([BRAND_TITLE, AUTH_TITLE]);
    expect(activeGroupTitle()).toBe(BRAND_TITLE);
    expect(query('[data-test="encryption-panel"]')).toBeNull();
    expect(mocks.status).not.toHaveBeenCalled();
  });

  it('is not offered to platform users without the view permission', async () => {
    mocks.codes = [];

    await mountPage();

    expect(groupTitles()).toEqual([BRAND_TITLE, AUTH_TITLE]);
    expect(activeGroupTitle()).toBe(BRAND_TITLE);
    expect(mocks.status).not.toHaveBeenCalled();
  });

  it('opens the group from ?group=encryption in the address', async () => {
    await mountPage({ group: 'encryption' });

    expect(activeGroupTitle()).toBe(ENCRYPTION_TITLE);
    expect(
      groupTabs()
        .find((tab) => tab.textContent?.trim() === ENCRYPTION_TITLE)!
        .getAttribute('aria-current'),
    ).toBe('true');
    expect(query('[data-test="encryption-panel"]')).not.toBeNull();
    expect(mocks.status).toHaveBeenCalledTimes(1);
  });

  it('opens a settings group named in the address too', async () => {
    await mountPage({ group: 'auth' });

    expect(activeGroupTitle()).toBe(AUTH_TITLE);
    expect(query('[data-test="encryption-panel"]')).toBeNull();
  });

  it('switches to the group when the address changes while the page is open', async () => {
    await mountPage({});
    expect(activeGroupTitle()).toBe(BRAND_TITLE);

    router.route.query = { group: 'encryption' };
    await flush();

    expect(activeGroupTitle()).toBe(ENCRYPTION_TITLE);
    expect(query('[data-test="encryption-panel"]')).not.toBeNull();
  });

  it('writes the clicked group into the address so 去配置 switches back from another group', async () => {
    await mountPage({ group: 'encryption' });

    await openGroup(AUTH_TITLE);
    expect(router.route.query).toEqual({ group: 'auth', pageKey: '/system/config' });
    expect(activeGroupTitle()).toBe(AUTH_TITLE);

    // 顶栏「去配置」跳到 ?group=encryption。
    router.route.query = { group: 'encryption' };
    await flush();

    expect(activeGroupTitle()).toBe(ENCRYPTION_TITLE);
  });

  it('keeps unsaved master key edits when switching to another group and back', async () => {
    await mountPage();
    await typeInto(testInput('encryption-key-id'), 'edited-key');

    await openGroup(AUTH_TITLE);
    await openGroup(ENCRYPTION_TITLE);

    expect(testInput('encryption-key-id').value).toBe('edited-key');
    // 切回时重新读取状态（各节点主密钥、重新加密进度），但不覆盖正在编辑的表单。
    expect(mocks.status).toHaveBeenCalledTimes(2);
  });

  it('shows the master key save instead of the settings save in this group', async () => {
    await mountPage();

    expect(buttonByText('system.texts.save')).toBeUndefined();
    expect(buttonByText('system.texts.configChanges')).toBeUndefined();
    expect(buttonByText('system.encryption.save')).not.toBeUndefined();
    expect(query('.system-config-form')).toBeNull();

    await openGroup(AUTH_TITLE);

    expect(buttonByText('system.texts.save')).not.toBeUndefined();
    expect(query('[data-test="encryption-save"]')).toBeNull();
    expect(query('[data-test="encryption-panel"]')).toBeNull();
  });

  it('reloads the master key status from the toolbar refresh button', async () => {
    await mountPage();
    expect(mocks.status).toHaveBeenCalledTimes(1);

    buttonByText('system.texts.refresh')!.click();
    await flush();

    expect(mocks.status).toHaveBeenCalledTimes(2);
    expect(mocks.settings).toHaveBeenCalledTimes(1);
  });

  it('keeps unsaved settings while visiting the group and still asks before leaving', async () => {
    const confirm = vi
      .spyOn(Modal, 'confirm')
      .mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    await mountPage({});
    await typeInto(settingInput(), 'Vogo Cloud');

    await openGroup(ENCRYPTION_TITLE);
    const next = vi.fn();
    mocks.leaveGuard!({}, {}, next);

    expect(next).not.toHaveBeenCalled();
    expect(confirm).toHaveBeenCalledWith(
      expect.objectContaining({ title: 'system.texts.thereAreUnsavedChanges' }),
    );

    await openGroup(BRAND_TITLE);
    expect(settingInput().value).toBe('Vogo Cloud');
    expect(query('.system-config-dirty')).not.toBeNull();
  });

  it('asks before leaving the page with unsaved master key edits, even from another group', async () => {
    const confirm = vi
      .spyOn(Modal, 'confirm')
      .mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    await mountPage();
    const next = vi.fn();
    mocks.leaveGuard!({}, {}, next);
    expect(next).toHaveBeenCalledTimes(1);
    expect(confirm).not.toHaveBeenCalled();

    await typeInto(testInput('encryption-key-id'), 'edited-key');
    await openGroup(AUTH_TITLE);
    mocks.leaveGuard!({}, {}, next);

    expect(next).toHaveBeenCalledTimes(1);
    expect(confirm).toHaveBeenCalledWith(
      expect.objectContaining({ title: 'system.texts.thereAreUnsavedChanges' }),
    );
    const unload = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(unload);
    expect(unload.defaultPrevented).toBe(true);
  });

  it('stops asking once the master key edits are changed back', async () => {
    const confirm = vi
      .spyOn(Modal, 'confirm')
      .mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    await mountPage();
    const original = testInput('encryption-key-id').value;
    await typeInto(testInput('encryption-key-id'), 'edited-key');
    await typeInto(testInput('encryption-key-id'), original);

    const next = vi.fn();
    mocks.leaveGuard!({}, {}, next);

    expect(next).toHaveBeenCalledTimes(1);
    expect(confirm).not.toHaveBeenCalled();
  });

  it('leaves without asking after the master key edits are saved', async () => {
    const confirm = vi
      .spyOn(Modal, 'confirm')
      .mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    await mountPage();
    await typeInto(testInput('encryption-key-id'), 'arn:aws:kms:us-east-1:123456789012:key/k2');

    await saveWithPassword('current-secret');
    const next = vi.fn();
    mocks.leaveGuard!({}, {}, next);

    expect(mocks.save).toHaveBeenCalledTimes(1);
    expect(next).toHaveBeenCalledTimes(1);
    expect(confirm).not.toHaveBeenCalled();
  });

  it('asks before the toolbar refresh discards unsaved master key edits', async () => {
    const confirm = vi
      .spyOn(Modal, 'confirm')
      .mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    await mountPage();
    await typeInto(testInput('encryption-key-id'), 'edited-key');

    buttonByText('system.texts.refresh')!.click();
    await flush();

    expect(confirm).toHaveBeenCalledWith(
      expect.objectContaining({ title: 'system.texts.thereAreUnsavedChanges' }),
    );
    expect(mocks.status).toHaveBeenCalledTimes(1);
    expect(testInput('encryption-key-id').value).toBe('edited-key');
  });
});

describe('encryption master key status', () => {
  it('warns that encrypted features are unavailable until a master key is configured', async () => {
    mocks.status.mockResolvedValue(status({ configured: false, current: null }));

    await mountPage();

    expect(query('[data-test="encryption-not-configured"]')?.textContent).toContain(
      'system.encryption.notConfiguredDescription',
    );
    expect(query('[data-test="encryption-configured"]')?.textContent?.trim()).toBe(
      'system.encryption.configuredNo',
    );
  });

  it('shows the current master key without the warning once configured', async () => {
    mocks.status.mockResolvedValue(status({ current: localKey(LOCAL_A) }));

    await mountPage();

    expect(query('[data-test="encryption-not-configured"]')).toBeNull();
    expect(query('[data-test="encryption-current-fingerprint"]')?.textContent?.trim()).toBe(
      LOCAL_A,
    );
  });
});

describe('encryption master key form', () => {
  it('switches between KMS fields and local master key fields', async () => {
    mocks.status.mockResolvedValue(status({ configured: false, current: null }));
    await mountPage();

    expect(query('[data-test="encryption-kms-fields"]')).not.toBeNull();
    expect(query('[data-test="encryption-local-fields"]')).toBeNull();

    query('[data-test="encryption-mode"] input[value="local"]')!.click();
    await flush();

    expect(query('[data-test="encryption-kms-fields"]')).toBeNull();
    expect(query('[data-test="encryption-local-fields"]')).not.toBeNull();
  });

  it('asks Azure for the Key Vault address and the key version', async () => {
    mocks.status.mockResolvedValue(
      status({
        current: masterKey({
          keyId: 'vogo-master',
          keyVersion: 'v1',
          provider: 'azure',
          region: 'https://vogo.vault.azure.net',
        }),
      }),
    );

    await mountPage();

    const labels = [...document.querySelectorAll('[data-test="encryption-kms-fields"] label')].map(
      (label) => label.textContent?.trim(),
    );
    expect(labels).toContain('system.encryption.vaultUrl');
    expect(labels).toContain('system.encryption.keyName');
    expect(testInput('encryption-key-version').value).toBe('v1');
  });

  it('saves the KMS settings with the current password and verification code', async () => {
    await mountPage();

    await saveWithPassword('current-secret', '123456');

    expect(mocks.save).toHaveBeenCalledWith({
      cacheExtendSeconds: 60,
      cacheInitialSeconds: 600,
      cacheMaxAgeSeconds: 259_200,
      cacheMaxEntries: 10_000,
      code: '123456',
      endpoint: '',
      fingerprint: '',
      keyId: 'arn:aws:kms:us-east-1:123456789012:key/k1',
      keyVersion: '',
      maxUses: 100_000_000,
      mode: 'kms',
      password: 'current-secret',
      provider: 'aws',
      region: 'us-east-1',
      resetSigningKey: false,
      reuseSeconds: 86_400,
    });
    expect(mocks.status).toHaveBeenCalledTimes(2);
    expect(mocks.saveSettings).not.toHaveBeenCalled();
  });

  it('sends only the fingerprint for a local master key', async () => {
    mocks.status.mockResolvedValue(status({ current: localKey(LOCAL_A) }));
    await mountPage();

    await saveWithPassword('current-secret');

    expect(mocks.save).toHaveBeenCalledWith(
      expect.objectContaining({
        code: '',
        fingerprint: LOCAL_A,
        keyId: '',
        mode: 'local',
        password: 'current-secret',
        provider: '',
        region: '',
      }),
    );
  });

  it('shows the key directory of the server that handled the request under the fingerprint list', async () => {
    mocks.status.mockResolvedValue(status({ current: localKey(LOCAL_A) }));
    await mountPage();

    expect(document.body.textContent).toContain(
      'system.encryption.fingerprintHint:{"dir":"/srv/vogo/master-keys"}',
    );
  });

  it('tells where to put a key that production only shows once', async () => {
    mocks.status.mockResolvedValue(status({ current: localKey(LOCAL_A) }));
    mocks.generate.mockResolvedValue({
      dir: '/data/vogo/master-keys',
      fileName: LOCAL_B_FILE,
      fingerprint: LOCAL_B,
      key: 'generated-key',
      saved: false,
    });
    await mountPage();

    buttonByText('system.encryption.generateKey')!.click();
    await flush();

    const steps = openModal().querySelector('ol.list-decimal');
    expect(steps?.querySelector('li')?.textContent?.trim()).toBe(
      `system.encryption.generatedStepSave:{"dir":"/data/vogo/master-keys","file":"${LOCAL_B_FILE}"}`,
    );
    expect(steps?.querySelectorAll('li')).toHaveLength(3);
    expect(openModal().textContent).not.toContain('system.encryption.generatedSavedNotice');
    expect(openModal().querySelector('[data-test="encryption-generated-adopt"]')).toBeNull();
    expect(mocks.status).toHaveBeenCalledTimes(1);
    expect(
      query('[data-test="encryption-fingerprint"] .ant-select-selection-item')?.textContent,
    ).toBe(LOCAL_A);
  });

  it('selects a key saved into this server and refreshes the fingerprint list outside production', async () => {
    mocks.status
      .mockResolvedValueOnce(status({ current: localKey(LOCAL_A) }))
      .mockResolvedValue(status({ current: localKey(LOCAL_A), localKeys: heldKeys() }));
    mocks.generate.mockResolvedValue(savedGeneratedKey());
    await mountPage();

    buttonByText('system.encryption.generateKey')!.click();
    await flush();

    expect(openModal().textContent).toContain(
      `system.encryption.generatedSavedNotice:{"dir":"/dev/server/vogo/master-keys","file":"${LOCAL_B_FILE}"}`,
    );
    expect(openModal().querySelectorAll('ol.list-decimal li')).toHaveLength(2);
    expect(mocks.status).toHaveBeenCalledTimes(2);
    expect(
      query('[data-test="encryption-fingerprint"] .ant-select-selection-item')?.textContent,
    ).toBe(LOCAL_B);
  });

  it('switches to a key saved into this server right from the dialog after the password check', async () => {
    mocks.status
      .mockResolvedValueOnce(status({ current: localKey(LOCAL_A) }))
      .mockResolvedValue(status({ current: localKey(LOCAL_A), localKeys: heldKeys() }));
    mocks.generate.mockResolvedValue(savedGeneratedKey());
    await mountPage();
    buttonByText('system.encryption.generateKey')!.click();
    await flush();

    query('[data-test="encryption-generated-adopt"]')!.click();
    await flush();
    const verify = query('[data-test="encryption-verify-password"]')!.closest<HTMLElement>(
      '.ant-modal-wrap',
    )!;
    await typeInto(testInput('encryption-verify-password', verify), 'current-secret');
    verify.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    await flush();

    expect(mocks.save).toHaveBeenCalledWith(
      expect.objectContaining({ fingerprint: LOCAL_B, mode: 'local', password: 'current-secret' }),
    );
  });

  it('keeps the generated key selected but unsaved when switching later', async () => {
    mocks.status
      .mockResolvedValueOnce(status({ current: localKey(LOCAL_A) }))
      .mockResolvedValue(status({ current: localKey(LOCAL_A), localKeys: heldKeys() }));
    mocks.generate.mockResolvedValue(savedGeneratedKey());
    await mountPage();
    buttonByText('system.encryption.generateKey')!.click();
    await flush();

    query('[data-test="encryption-generated-later"]')!.click();
    await flush();

    expect(mocks.save).not.toHaveBeenCalled();
    const current = `system.encryption.localKeySummary:${JSON.stringify({ fingerprint: LOCAL_A })}`;
    expect(query('[data-test="encryption-pending-switch"]')?.textContent?.trim()).toBe(
      `system.encryption.pendingSwitch:${JSON.stringify({
        button: 'system.encryption.save',
        selected: LOCAL_B,
        current,
      })}`,
    );
  });

  it('does not warn about an unsaved switch while the current key stays selected', async () => {
    mocks.status.mockResolvedValue(status({ current: localKey(LOCAL_A) }));

    await mountPage();

    expect(query('[data-test="encryption-pending-switch"]')).toBeNull();
  });

  it('marks each local key with its role and generation time, current first', async () => {
    mocks.status.mockResolvedValue(
      status({ current: localKey(LOCAL_A), history: [localKey(LOCAL_C)], localKeys: heldKeys() }),
    );
    await mountPage();

    query('[data-test="encryption-fingerprint"] .ant-select-selector')!.dispatchEvent(
      new MouseEvent('mousedown', { bubbles: true }),
    );
    await flush();

    const options = [
      ...document.querySelectorAll<HTMLElement>('[data-test="encryption-fingerprint-option"]'),
    ].map((option) => [...option.children].map((part) => part.textContent?.trim()).join(' '));
    expect(options).toEqual([
      `${LOCAL_A} system.encryption.keyRoles.current system.encryption.keyGeneratedAt:{"time":"2026-12-01 15:00:00"}`,
      `${LOCAL_B} system.encryption.keyRoles.unused system.encryption.keyGeneratedAt:{"time":"2026-12-07 08:21:59"}`,
      `${LOCAL_C} system.encryption.keyRoles.history system.encryption.keyGeneratedAtUnknown`,
    ]);
  });

  it('offers to reset the signing key only when it can no longer be decrypted', async () => {
    mocks.status.mockResolvedValue(status({ current: localKey(LOCAL_A) }));
    await mountPage();
    expect(query('[data-test="encryption-signing-unreadable"]')).toBeNull();
    query('[data-test="encryption-save"]')!.click();
    await flush();
    expect(openModal().querySelector('[data-test="encryption-reset-signing-key"]')).toBeNull();
  });

  it('warns about an unreadable signing key and sends the reset choice', async () => {
    mocks.status.mockResolvedValue(
      status({ current: localKey(LOCAL_A), signingKeyState: 'unreadable' }),
    );
    await mountPage();
    expect(query('[data-test="encryption-signing-unreadable"]')).not.toBeNull();

    query('[data-test="encryption-save"]')!.click();
    await flush();
    await typeInto(testInput('encryption-verify-password', openModal()), 'current-secret');
    await confirmModal();
    expect(mocks.save).toHaveBeenLastCalledWith(
      expect.objectContaining({ resetSigningKey: false }),
    );

    query('[data-test="encryption-save"]')!.click();
    await flush();
    await typeInto(testInput('encryption-verify-password', openModal()), 'current-secret');
    testInput('encryption-reset-signing-key', openModal()).click();
    await flush();
    await confirmModal();
    expect(mocks.save).toHaveBeenLastCalledWith(
      expect.objectContaining({ password: 'current-secret', resetSigningKey: true }),
    );
  });

  it('does not save without the current password', async () => {
    await mountPage();

    query('[data-test="encryption-save"]')!.click();
    await flush();
    await confirmModal();

    expect(mocks.save).not.toHaveBeenCalled();
    expect(openModal().textContent).toContain('system.encryption.passwordRequired');
  });

  it('shows the durations in days, hours and minutes', async () => {
    await mountPage();

    const extras = [...document.querySelectorAll('.ant-form-item-extra')].map((extra) =>
      extra.textContent?.trim(),
    );
    expect(extras).toContain('system.encryption.units.days:{"count":1}');
    expect(extras).toContain('system.encryption.units.minutes:{"count":10}');
    expect(extras).toContain('system.encryption.units.days:{"count":3}');
  });

  it('hides editing from users who can only view', async () => {
    mocks.codes = ['system:encryption:list'];

    await mountPage();

    expect(query('[data-test="encryption-panel"]')).not.toBeNull();
    expect(query('[data-test="encryption-save"]')).toBeNull();
    expect(testInput('encryption-key-id').disabled).toBe(true);
  });
});

describe('local master keys on each node', () => {
  it('flags nodes missing the current local master key', async () => {
    mocks.status.mockResolvedValue(
      status({
        current: localKey(LOCAL_A),
        nodes: [
          { fingerprints: [LOCAL_A, LOCAL_B], node: 'node-1', seenAt: '2026-12-06T08:00:00Z' },
          { fingerprints: [LOCAL_B], node: 'node-2', seenAt: '2026-12-06T08:00:00Z' },
        ],
      }),
    );

    await mountPage();

    const rows = [...document.querySelectorAll<HTMLElement>('.ant-table-row')].filter((row) =>
      row.querySelector('[data-test="encryption-node-name"]'),
    );
    expect(rows).toHaveLength(2);
    const [healthy, missing] = rows;
    expect(healthy!.querySelector('[data-test="encryption-node-missing-current"]')).toBeNull();
    expect(
      healthy!
        .querySelector('[data-test="encryption-node-name"]')!
        .classList.contains('text-destructive'),
    ).toBe(false);
    expect(
      missing!.querySelector('[data-test="encryption-node-missing-current"]')?.textContent?.trim(),
    ).toBe(`system.encryption.nodeMissingCurrent:{"fingerprint":"${LOCAL_A}"}`);
    expect(
      missing!
        .querySelector('[data-test="encryption-node-name"]')!
        .classList.contains('text-destructive'),
    ).toBe(true);
  });

  it('marks each held key with its role: current, then unused, then previous', async () => {
    mocks.status.mockResolvedValue(
      status({
        current: localKey(LOCAL_A),
        history: [localKey(LOCAL_C)],
        nodes: [
          {
            fingerprints: [LOCAL_C, LOCAL_B, LOCAL_A],
            node: 'node-1',
            seenAt: '2026-12-06T08:00:00Z',
          },
        ],
      }),
    );

    await mountPage();

    const tags = [...document.querySelectorAll<HTMLElement>('[data-test="encryption-node-key"]')];
    expect(tags.map((tag) => tag.textContent?.replaceAll(/\s+/g, ' ').trim())).toEqual([
      `${LOCAL_A} system.encryption.keyRoles.current`,
      `${LOCAL_B} system.encryption.keyRoles.unused`,
      `${LOCAL_C} system.encryption.keyRoles.history`,
    ]);
    expect(tags[0]!.classList.contains('ant-tag-blue')).toBe(true);
    expect(tags[2]!.classList.contains('ant-tag-purple')).toBe(true);
  });

  it('does not flag nodes for the current key when KMS is used', async () => {
    mocks.status.mockResolvedValue(
      status({
        nodes: [{ fingerprints: [], node: 'node-1', seenAt: '2026-12-06T08:00:00Z' }],
      }),
    );

    await mountPage();

    expect(query('[data-test="encryption-node-missing-current"]')).toBeNull();
  });
});

describe('previous master keys', () => {
  const retiredEarly = localKey(LOCAL_A, { retiredAt: '2026-12-02T08:00:00Z' });
  const retiredLate = localKey(LOCAL_B, { retiredAt: '2026-12-05T08:00:00Z' });

  function remainingTexts() {
    return [...document.querySelectorAll('[data-test="encryption-history-remaining"]')].map(
      (cell) => [...cell.children].map((part) => part.textContent?.trim()),
    );
  }

  it('shows how much data the last re-encryption left under each previous key', async () => {
    mocks.status.mockResolvedValue(
      status({
        history: [retiredEarly, retiredLate],
        rewrap: {
          done: 12,
          failed: 0,
          fields: 12,
          finishedAt: '2026-12-03T09:00:00Z',
          lastError: '',
          remaining: { [`local:${LOCAL_B}`]: 5, [masterKey().ref]: 40 },
          rewrapped: 45,
          rows: 300,
          startedAt: '2026-12-03T08:00:00Z',
          startedBy: 'admin',
          state: 'finished',
        },
      }),
    );

    await mountPage();

    expect(remainingTexts()).toEqual([
      ['system.encryption.remainingCount:{"count":0}'],
      [
        'system.encryption.remainingCount:{"count":5}',
        'system.encryption.remainingStates.beforeRetired',
      ],
    ]);
  });

  it('says the data has not been counted before any re-encryption ran', async () => {
    mocks.status.mockResolvedValue(status({ history: [retiredEarly] }));

    await mountPage();

    expect(remainingTexts()).toEqual([['system.encryption.remainingStates.notCounted']]);
  });

  it('deletes a previous key with the current password', async () => {
    mocks.status.mockResolvedValue(status({ history: [retiredEarly] }));
    await mountPage();

    buttonByText('operations.common.delete')!.click();
    await flush();
    await typeInto(testInput('encryption-verify-password', openModal()), 'current-secret');
    await confirmModal();

    expect(mocks.removeHistory).toHaveBeenCalledWith({
      code: '',
      password: 'current-secret',
      ref: `local:${LOCAL_A}`,
    });
  });
});

describe('re-encryption progress', () => {
  const running = {
    done: 3,
    failed: 1,
    fields: 12,
    finishedAt: '',
    lastError: 'decrypt failed',
    remaining: {},
    rewrapped: 20,
    rows: 100,
    startedAt: '2026-12-06T08:00:00Z',
    startedBy: 'admin',
    state: 'running',
  };

  it('refreshes every three seconds while running and stops after leaving the page', async () => {
    mocks.status.mockResolvedValue(status({ rewrap: running }));
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    const leave = await mountPage({ group: 'encryption', settle: flushFakeTimers });

    expect(query('[data-test="encryption-rewrap-progress"]')?.textContent?.trim()).toBe(
      'system.encryption.rewrapProgressText:{"done":3,"failed":1,"fields":12,"rewrapped":20,"rows":100}',
    );
    expect(query('[data-test="encryption-rewrap-error"]')?.textContent?.trim()).toBe(
      'decrypt failed',
    );
    expect(mocks.status).toHaveBeenCalledTimes(1);

    await vi.advanceTimersByTimeAsync(3000);
    expect(mocks.status).toHaveBeenCalledTimes(2);

    leave();
    await vi.advanceTimersByTimeAsync(9000);
    expect(mocks.status).toHaveBeenCalledTimes(2);
  });

  it('stops refreshing after switching to another group', async () => {
    mocks.status.mockResolvedValue(status({ rewrap: running }));
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    await mountPage({ group: 'encryption', settle: flushFakeTimers });
    expect(mocks.status).toHaveBeenCalledTimes(1);

    groupTabs()
      .find((tab) => tab.textContent?.trim() === AUTH_TITLE)!
      .click();
    await flushFakeTimers();
    await vi.advanceTimersByTimeAsync(9000);

    expect(query('[data-test="encryption-panel"]')).toBeNull();
    expect(mocks.status).toHaveBeenCalledTimes(1);
  });

  it('resumes refreshing after switching back to the group', async () => {
    mocks.status.mockResolvedValue(status({ rewrap: running }));
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    await mountPage({ group: 'encryption', settle: flushFakeTimers });

    groupTabs()
      .find((tab) => tab.textContent?.trim() === AUTH_TITLE)!
      .click();
    await flushFakeTimers();
    groupTabs()
      .find((tab) => tab.textContent?.trim() === ENCRYPTION_TITLE)!
      .click();
    await flushFakeTimers();
    expect(mocks.status).toHaveBeenCalledTimes(2);

    await vi.advanceTimersByTimeAsync(3000);
    expect(mocks.status).toHaveBeenCalledTimes(3);
  });
});
