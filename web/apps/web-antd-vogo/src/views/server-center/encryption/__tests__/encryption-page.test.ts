import type { Component, FunctionalComponent, Slots } from 'vue';

import { createApp, h, KeepAlive, nextTick, ref } from 'vue';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import EncryptionPage from '../index.vue';

const mocks = vi.hoisted(() => ({
  codes: ['server-center:encryption:list', 'server-center:encryption:manage'],
  generate: vi.fn(),
  push: vi.fn(),
  leaveGuard: undefined as
    | ((to: unknown, from: unknown, next: (value?: boolean) => void) => void)
    | undefined,
  removeHistory: vi.fn(),
  rewrap: vi.fn(),
  save: vi.fn(),
  status: vi.fn(),
  tenantId: 'default',
}));
vi.mock('vue-router', () => ({
  onBeforeRouteLeave: (guard: typeof mocks.leaveGuard) => {
    mocks.leaveGuard = guard;
  },
  useRouter: () => ({ push: mocks.push }),
}));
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
  useUserStore: () => ({ userInfo: { tenantId: mocks.tenantId } }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/api/server-center/encryption', () => ({
  generateLocalMasterKeyApi: mocks.generate,
  getEncryptionStatusApi: mocks.status,
  removeEncryptionHistoryApi: mocks.removeHistory,
  updateEncryptionApi: mocks.save,
  startEncryptionRewrapApi: mocks.rewrap,
}));

const LOCAL_A = 'aaaaaaaaaaaaaaaa';
const LOCAL_B = 'bbbbbbbbbbbbbbbb';
const LOCAL_C = 'cccccccccccccccc';
const LOCAL_B_FILE = `${LOCAL_B}-20261207T002159Z.key`;
const cleanup: (() => void)[] = [];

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

/** 生成后已写进处理请求的 Server 节点主密钥目录的主密钥（接口不返回主密钥内容）。 */
function savedGeneratedKey() {
  return { dir: '/dev/server/vogo/master-keys', fileName: LOCAL_B_FILE, fingerprint: LOCAL_B };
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
    masterKeys: [],
    nodeProbes: [],
    onlineNodes: 1,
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
  settle?: () => Promise<void>;
}

/** 打开「Server中心 → 加密主密钥」页，返回离开页面（卸载）的函数。 */
async function mountPage(options: MountOptions = {}) {
  return mountComponent(EncryptionPage, options);
}

async function mountComponent(component: Component, options: MountOptions = {}) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(component) });
  app.use(Antd);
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

/** 标签页切换：页面由 KeepAlive 保留，shown 为 false 时切到别的页面。 */
const shown = ref(true);
const TabbedPages: FunctionalComponent = () =>
  h(KeepAlive, null, [shown.value ? h(EncryptionPage) : h('section', 'another page')]);

function query(selector: string) {
  return document.querySelector<HTMLElement>(selector);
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
  mocks.codes = ['server-center:encryption:list', 'server-center:encryption:manage'];
  mocks.tenantId = 'default';
  mocks.leaveGuard = undefined;
  shown.value = true;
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

describe('encryption master key page in Server Center', () => {
  it('reloads the master key status from the toolbar refresh button', async () => {
    await mountPage();
    expect(mocks.status).toHaveBeenCalledTimes(1);

    query('[data-test="encryption-reload"]')!.click();
    await flush();

    expect(mocks.status).toHaveBeenCalledTimes(2);
  });

  it('leaves without asking when nothing was edited', async () => {
    const confirm = vi
      .spyOn(Modal, 'confirm')
      .mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    await mountPage();
    const next = vi.fn();

    mocks.leaveGuard!({}, {}, next);

    expect(next).toHaveBeenCalledTimes(1);
    expect(confirm).not.toHaveBeenCalled();
  });

  it('asks before leaving the page or closing the browser with unsaved master key edits', async () => {
    const confirm = vi
      .spyOn(Modal, 'confirm')
      .mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    await mountPage();
    await typeInto(testInput('encryption-key-id'), 'edited-key');
    const next = vi.fn();

    mocks.leaveGuard!({}, {}, next);

    expect(next).not.toHaveBeenCalled();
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

    query('[data-test="encryption-reload"]')!.click();
    await flush();

    expect(confirm).toHaveBeenCalledWith(
      expect.objectContaining({ title: 'system.texts.thereAreUnsavedChanges' }),
    );
    expect(mocks.status).toHaveBeenCalledTimes(1);
    expect(testInput('encryption-key-id').value).toBe('edited-key');
  });

  it('keeps unsaved edits when switching to another tab and back', async () => {
    await mountComponent(TabbedPages);
    await typeInto(testInput('encryption-key-id'), 'edited-key');

    shown.value = false;
    await flush();
    shown.value = true;
    await flush();

    expect(testInput('encryption-key-id').value).toBe('edited-key');
    // 切回时重新读取状态（主密钥持有情况、重新加密进度），但不覆盖正在编辑的表单。
    expect(mocks.status).toHaveBeenCalledTimes(2);
  });
});

describe('encryption master key status', () => {
  it('shows per-node results even with cloud keys and read-only access', async () => {
    mocks.codes = ['server-center:encryption:list'];
    const states = ['ok', 'fail', 'expired', 'pending', 'unconfigured'];
    mocks.status.mockResolvedValue(
      status({
        current: masterKey(),
        onlineNodes: states.length,
        nodeProbes: states.map((probeStatus, nodeId) => ({
          name: `worker-${nodeId}`,
          nodeId,
          probedAt: probeStatus === 'pending' ? '' : '2026-12-18T03:00:01Z',
          probeCheck: 'unwrap',
          probeReason: 'kms_denied',
          probeStatus,
        })),
      }),
    );
    await mountPage();
    const rows = document.querySelectorAll('[data-test="encryption-probes"] tr.ant-table-row');
    expect(rows).toHaveLength(states.length);
    expect(rows[0]?.textContent).toContain('worker-0');
    expect(rows[0]?.textContent).toContain('probe.ok');
    expect(rows[1]?.textContent).toContain('probe.checks.unwrap');
    expect(rows[1]?.textContent).toContain('probe.reasons.kms_denied');
    expect(rows[2]?.textContent).toContain('probe.expired');
    expect(rows[2]?.textContent).not.toContain('kms_denied');
    expect(rows[3]?.textContent).toContain('probe.pending');
    expect(rows[4]?.textContent).toContain('probe.unconfigured');
  });

  it('warns that encrypted features are unavailable until a master key is configured', async () => {
    mocks.status.mockResolvedValue(status({ configured: false, current: null }));

    await mountPage();

    expect(query('[data-test="encryption-not-configured"]')?.textContent).toContain(
      'server-center.encryption.notConfiguredDescription',
    );
    expect(query('[data-test="encryption-configured"]')?.textContent?.trim()).toBe(
      'server-center.encryption.configuredNo',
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
    expect(labels).toContain('server-center.encryption.vaultUrl');
    expect(labels).toContain('server-center.encryption.keyName');
    expect(testInput('encryption-key-version').value).toBe('v1');
  });

  it('offers the official KMS addresses and warns when a custom one is entered', async () => {
    await mountPage();
    const endpointExtra = () =>
      testInput('encryption-endpoint')
        .closest('.ant-form-item')
        ?.querySelector('.ant-form-item-extra')?.textContent;

    await typeInto(testInput('encryption-endpoint'), 'https://kms.us-east-1.amazonaws.com');
    expect(endpointExtra()).toBe('server-center.encryption.endpointHint');

    await typeInto(testInput('encryption-endpoint'), 'https://kms.attacker.example');
    expect(endpointExtra()).toBe('server-center.encryption.endpointCustomWarning');
  });

  it('hides the endpoint for Azure, which uses the Key Vault address', async () => {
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

    expect(query('[data-test="encryption-endpoint"]')).toBeNull();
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
      'server-center.encryption.fingerprintHint:{"dir":"/srv/vogo/master-keys"}',
    );
  });

  // 主密钥只在 Server 节点的主密钥目录里：生成后页面只给指纹和文件名，不显示内容，别的节点去 Server中心同步。
  it('never shows the generated key and points to Server Center to sync it', async () => {
    mocks.codes.push('server-center:node:list');
    mocks.status.mockResolvedValue(status({ current: localKey(LOCAL_A) }));
    mocks.generate.mockResolvedValue(savedGeneratedKey());
    await mountPage();

    buttonByText('server-center.encryption.generateKey')!.click();
    await flush();

    expect(openModal().querySelector('input')).toBeNull();
    expect(openModal().textContent).toContain('server-center.encryption.generatedStepSync');
    openModal().querySelector<HTMLElement>('[data-test="encryption-generated-sync"]')!.click();
    await flush();
    expect(mocks.push).toHaveBeenCalledWith('/server-center/nodes');
  });

  it('selects a key saved into this server and refreshes the fingerprint list outside production', async () => {
    mocks.status
      .mockResolvedValueOnce(status({ current: localKey(LOCAL_A) }))
      .mockResolvedValue(status({ current: localKey(LOCAL_A), localKeys: heldKeys() }));
    mocks.generate.mockResolvedValue(savedGeneratedKey());
    await mountPage();

    buttonByText('server-center.encryption.generateKey')!.click();
    await flush();

    expect(openModal().textContent).toContain(
      `server-center.encryption.generatedSavedNotice:{"dir":"/dev/server/vogo/master-keys","file":"${LOCAL_B_FILE}"}`,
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
    buttonByText('server-center.encryption.generateKey')!.click();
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
    buttonByText('server-center.encryption.generateKey')!.click();
    await flush();

    query('[data-test="encryption-generated-later"]')!.click();
    await flush();

    expect(mocks.save).not.toHaveBeenCalled();
    const current = `server-center.encryption.localKeySummary:${JSON.stringify({ fingerprint: LOCAL_A })}`;
    expect(query('[data-test="encryption-pending-switch"]')?.textContent?.trim()).toBe(
      `server-center.encryption.pendingSwitch:${JSON.stringify({
        button: 'server-center.encryption.save',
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
      `${LOCAL_A} server-center.masterKeyRoles.current server-center.encryption.keyGeneratedAt:{"time":"2026-12-01 15:00:00"}`,
      `${LOCAL_B} server-center.masterKeyRoles.unused server-center.encryption.keyGeneratedAt:{"time":"2026-12-07 08:21:59"}`,
      `${LOCAL_C} server-center.masterKeyRoles.history server-center.encryption.keyGeneratedAtUnknown`,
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
    expect(openModal().textContent).toContain('server-center.encryption.passwordRequired');
  });

  it('shows the durations in days, hours and minutes', async () => {
    await mountPage();

    const extras = [...document.querySelectorAll('.ant-form-item-extra')].map((extra) =>
      extra.textContent?.trim(),
    );
    expect(extras).toContain('server-center.encryption.units.days:{"count":1}');
    expect(extras).toContain('server-center.encryption.units.minutes:{"count":10}');
    expect(extras).toContain('server-center.encryption.units.days:{"count":3}');
  });

  it('hides editing from users who can only view', async () => {
    mocks.codes = ['server-center:encryption:list'];

    await mountPage();

    expect(query('[data-test="encryption-panel"]')).not.toBeNull();
    expect(query('[data-test="encryption-save"]')).toBeNull();
    expect(testInput('encryption-key-id').disabled).toBe(true);
  });
});

describe('local master keys held by the server nodes', () => {
  function holding(fingerprint: string, role: string, held: number, missingNodes: string[] = []) {
    return { fingerprint, generatedAt: '', held, missingNodes, role };
  }

  function rows() {
    return [
      ...document.querySelectorAll('[data-test="encryption-local-keys"] tr.ant-table-row'),
    ].map((row) => [...row.querySelectorAll('td')].map((cell) => cell.textContent?.trim()));
  }

  it('lists how many online nodes hold each key and where it is missing', async () => {
    mocks.codes.push('server-center:node:list');
    mocks.status.mockResolvedValue(
      status({
        current: localKey(LOCAL_A),
        history: [localKey(LOCAL_C)],
        masterKeys: [
          holding(LOCAL_A, 'current', 2, ['node-b #1']),
          holding(LOCAL_C, 'history', 3),
          holding(LOCAL_B, 'unused', 1, ['node-b #1', 'node-c #2']),
        ],
        onlineNodes: 3,
      }),
    );

    await mountPage();

    const [current, previous, unused] = rows();
    expect(current?.slice(-2)).toEqual([
      'server-center.encryption.localKeys.holderCount:{"held":2,"online":3}',
      'server-center.encryption.localKeys.missingOn:{"nodes":"node-b #1"}',
    ]);
    expect(previous?.slice(-2)).toEqual([
      'server-center.encryption.localKeys.holderCount:{"held":3,"online":3}',
      '—',
    ]);
    expect(unused?.[1]).toBe('server-center.masterKeyRoles.unused');
    const missing = [
      ...document.querySelectorAll<HTMLElement>('[data-test="encryption-local-key-missing"]'),
    ];
    expect(missing.map((cell) => cell.className.includes('text-red-500'))).toEqual([true, false]);

    query('[data-test="encryption-open-server-nodes"]')!.click();
    expect(mocks.push).toHaveBeenCalledWith('/server-center/nodes');
  });

  it('says an unregistered key cannot be synced instead of listing where it is missing', async () => {
    mocks.status.mockResolvedValue(
      status({
        current: localKey(LOCAL_A),
        masterKeys: [holding(LOCAL_A, 'current', 2), holding(LOCAL_B, 'unregistered', 1, ['b #1'])],
        onlineNodes: 2,
      }),
    );

    await mountPage();

    expect(query('[data-test="encryption-local-key-unregistered"]')).not.toBeNull();
    expect(query('[data-test="encryption-local-key-missing"]')).toBeNull();
    expect(query('[data-test="encryption-open-server-nodes"]')).toBeNull();
  });

  it('hides the list when KMS is used and no previous key is local', async () => {
    mocks.status.mockResolvedValue(
      status({ masterKeys: [holding(LOCAL_B, 'unused', 1)], onlineNodes: 1 }),
    );

    await mountPage();

    expect(query('[data-test="encryption-local-keys"]')).toBeNull();
  });

  it('still lists the keys while a previous key is local, since old data needs it', async () => {
    mocks.status.mockResolvedValue(
      status({ history: [localKey(LOCAL_C)], masterKeys: [holding(LOCAL_C, 'history', 1)] }),
    );

    await mountPage();

    expect(query('[data-test="encryption-local-keys"]')).not.toBeNull();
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
      ['server-center.encryption.remainingCount:{"count":0}'],
      [
        'server-center.encryption.remainingCount:{"count":5}',
        'server-center.encryption.remainingStates.beforeRetired',
      ],
    ]);
  });

  it('says the data has not been counted before any re-encryption ran', async () => {
    mocks.status.mockResolvedValue(status({ history: [retiredEarly] }));

    await mountPage();

    expect(remainingTexts()).toEqual([['server-center.encryption.remainingStates.notCounted']]);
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
    const leave = await mountPage({ settle: flushFakeTimers });

    expect(query('[data-test="encryption-rewrap-progress"]')?.textContent?.trim()).toBe(
      'server-center.encryption.rewrapProgressText:{"done":3,"failed":1,"fields":12,"rewrapped":20,"rows":100}',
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

  it('stops refreshing after switching to another tab and resumes when back', async () => {
    mocks.status.mockResolvedValue(status({ rewrap: running }));
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    await mountComponent(TabbedPages, { settle: flushFakeTimers });
    expect(mocks.status).toHaveBeenCalledTimes(1);

    shown.value = false;
    await flushFakeTimers();
    await vi.advanceTimersByTimeAsync(9000);
    expect(mocks.status).toHaveBeenCalledTimes(1);

    shown.value = true;
    await flushFakeTimers();
    expect(mocks.status).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(3000);
    expect(mocks.status).toHaveBeenCalledTimes(3);
  });
});
