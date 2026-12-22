import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import LogForwardPage from '../index.vue';

const mocks = vi.hoisted(() => ({
  backlog: vi.fn(),
  delete: vi.fn(),
  list: vi.fn(),
  notices: vi.fn(),
  resend: vi.fn(),
  save: vi.fn(),
  status: vi.fn(),
  tenantId: 'default',
  tenants: vi.fn(),
  test: vi.fn(),
}));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
}));
vi.mock('#/api/request', () => ({ requestClient: {} }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('@vben/stores', () => ({
  useAccessStore: () => ({ browserSession: '' }),
  useUserStore: () => ({ userInfo: { tenantId: mocks.tenantId } }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.extra?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/api/monitor/log-forward', () => ({
  deleteLogForwardApi: mocks.delete,
  getLogForwardBacklogApi: mocks.backlog,
  getLogForwardListApi: mocks.list,
  getLogForwardNoticesApi: mocks.notices,
  resendLogForwardApi: mocks.resend,
  createLogForwardApi: mocks.save,
  updateLogForwardApi: mocks.save,
  setLogForwardStatusApi: mocks.status,
  testLogForwardApi: mocks.test,
}));
vi.mock('#/api/tenant/tenant', () => ({ getTenantListApi: mocks.tenants }));

const RFC3339_WITH_OFFSET = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}[+-]\d{2}:\d{2}$/;
const cleanup: (() => void)[] = [];

function target(overrides: Record<string, unknown> = {}) {
  return {
    createdAt: '2026-12-06T08:00:00Z',
    effectiveFrom: '2026-12-06T08:00:00Z',
    enabled: true,
    id: '101',
    includeBodies: true,
    kind: 'http',
    lastError: '',
    lastErrorAt: '',
    lastSuccessAt: '2026-12-06T09:30:00Z',
    logTypes: ['operation', 'admin_login'],
    name: 'siem',
    revision: 1,
    runtimeDropped: 0,
    scopeTenantIds: [],
    secretSet: true,
    settings: {
      authMode: '',
      brokers: [],
      headerName: 'Authorization',
      index: '',
      saslMechanism: '',
      sourceType: '',
      tls: false,
      topic: '',
      url: 'https://logs.example.com/ingest',
      username: '',
    },
    tenantScope: 'platform',
    updatedAt: '2026-12-06T08:00:00Z',
    ...overrides,
  };
}

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(LogForwardPage) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function buttons(text: string) {
  return [...document.querySelectorAll<HTMLButtonElement>('button')].filter(
    (item) => item.textContent?.trim() === text,
  );
}

async function moreEntry(text: string) {
  await clickButton('common.more');
  return [...document.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')].find(
    (item) => item.textContent?.trim() === text,
  );
}

async function clickButton(text: string) {
  buttons(text)[0]!.click();
  await flush();
}

function openModal() {
  return [...document.querySelectorAll<HTMLElement>('.ant-drawer-open, .ant-modal-wrap')].find(
    (wrap) => wrap.style.display !== 'none',
  )!;
}

async function confirmModal() {
  openModal()
    .querySelector<HTMLButtonElement>(
      ':is(.ant-modal-footer, .ant-drawer-footer) .ant-btn-primary',
    )!
    .click();
  await flush();
}

function logTypeChoices() {
  return [
    ...openModal().querySelectorAll<HTMLElement>('[data-test="log-forward-log-types"] label'),
  ].map((label) => label.textContent?.trim());
}

beforeEach(() => {
  mocks.tenantId = 'default';
  mocks.list.mockResolvedValue({ items: [target()] });
  mocks.save.mockResolvedValue({ id: '101' });
  mocks.resend.mockResolvedValue({});
  mocks.tenants.mockResolvedValue({ items: [], total: 0 });
});
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('log forwarding list', () => {
  it('lists each target with its type, log types, scope and delivery state', async () => {
    mocks.list.mockResolvedValue({
      items: [
        target({
          kind: 'kafka',
          lastError: 'connection refused',
          lastErrorAt: '2026-12-06T10:00:00Z',
          logTypes: ['operation', 'runtime'],
          name: 'kafka-main',
          runtimeDropped: 12,
          scopeTenantIds: ['acme', 'globex'],
          tenantScope: 'include',
        }),
      ],
    });

    await mountPage();

    const table = document.querySelector('.ant-table')!.textContent;
    expect(table).toContain('kafka-main');
    expect(table).toContain('operations.logForward.kinds.kafka');
    expect(table).toContain('operations.logForward.logTypes.operation');
    expect(table).toContain('operations.logForward.logTypes.runtime');
    expect(table).toContain('operations.logForward.scopes.include');
    expect(table).toContain('acme');
    expect(document.querySelector('[data-test="log-forward-error"]')?.textContent?.trim()).toBe(
      'connection refused',
    );
    expect(
      document.querySelector('[data-test="log-forward-runtime-dropped"]')?.textContent?.trim(),
    ).toBe('12');
    expect(await moreEntry('operations.logForward.notices')).toBeDefined();
    expect(document.querySelector('[data-test="log-forward-recovered"]')).toBeNull();
  });

  it('marks a failure as recovered once a later delivery succeeded', async () => {
    mocks.list.mockResolvedValue({
      items: [target({ lastError: 'timeout', lastErrorAt: '2026-12-06T09:00:00Z' })],
    });

    await mountPage();

    expect(document.querySelector('[data-test="log-forward-recovered"]')?.textContent?.trim()).toBe(
      'operations.logForward.recovered',
    );
    expect(document.querySelector('[data-test="log-forward-error"]')?.className).not.toContain(
      'text-destructive',
    );
  });

  it('shows no dropped-lines warning when nothing was dropped', async () => {
    await mountPage();

    expect(document.querySelector('[data-test="log-forward-runtime-dropped"]')).toBeNull();
  });
});

describe('log forwarding editor', () => {
  it('lets the platform choose runtime logs and the tenant scope', async () => {
    await mountPage();
    await clickButton('operations.logForward.add');

    expect(logTypeChoices()).toContain('operations.logForward.logTypes.runtime');
    expect(openModal().querySelector('[data-test="log-forward-scope"]')).not.toBeNull();
    expect(openModal().querySelector('[data-test="log-forward-tenant-hint"]')).toBeNull();
  });

  it('hides runtime logs and the tenant scope from tenant users', async () => {
    mocks.tenantId = 'acme';
    mocks.list.mockResolvedValue({ items: [target({ tenantScope: 'own' })] });
    await mountPage();

    expect(document.querySelector('.ant-table')!.textContent).not.toContain(
      'operations.logForward.tenantScope',
    );
    expect(await moreEntry('operations.logForward.notices')).toBeUndefined();

    await clickButton('operations.logForward.add');

    expect(logTypeChoices()).toContain('operations.logForward.logTypes.operation');
    expect(logTypeChoices()).not.toContain('operations.logForward.logTypes.runtime');
    expect(openModal().querySelector('[data-test="log-forward-scope"]')).toBeNull();
    expect(openModal().querySelector('[data-test="log-forward-tenant-hint"]')).not.toBeNull();
  });

  it('keeps the saved secret when an edit leaves the secret empty', async () => {
    mocks.tenantId = 'acme';
    mocks.list.mockResolvedValue({ items: [target({ tenantScope: 'own' })] });
    await mountPage();
    await clickButton('operations.common.edit');

    expect(
      openModal().querySelector<HTMLInputElement>(
        '[data-test="log-forward-secret"] input, input[data-test="log-forward-secret"]',
      )?.placeholder,
    ).toBe('operations.logForward.secretKept');

    await confirmModal();

    expect(mocks.save).toHaveBeenCalledWith(
      expect.objectContaining({
        id: '101',
        keepSecret: true,
        kind: 'http',
        logTypes: ['operation', 'admin_login'],
        secret: '',
        settings: expect.objectContaining({
          headerName: 'Authorization',
          url: 'https://logs.example.com/ingest',
        }),
        tenantScope: 'own',
      }),
    );
  });

  it('asks for the secret again after the address changes', async () => {
    mocks.list.mockResolvedValue({ items: [target({ tenantScope: 'platform' })] });
    await mountPage();
    await clickButton('operations.common.edit');
    const url = openModal().querySelector<HTMLInputElement>(
      '[data-test="log-forward-url"] input, input[data-test="log-forward-url"]',
    )!;
    url.value = 'https://other.example.net/ingest';
    url.dispatchEvent(new Event('input'));
    await flush();

    expect(
      openModal().querySelector<HTMLInputElement>(
        '[data-test="log-forward-secret"] input, input[data-test="log-forward-secret"]',
      )?.placeholder,
    ).not.toBe('operations.logForward.secretKept');

    await confirmModal();

    expect(mocks.save).not.toHaveBeenCalled();
    expect(
      [...openModal().querySelectorAll('.ant-form-item-explain-error')].map((error) =>
        error.textContent?.trim(),
      ),
    ).toEqual([
      'operations.logForward.secretRequired:{"label":"operations.logForward.secretLabels.http"}',
    ]);
  });

  it('reports each missing field of a new target once', async () => {
    await mountPage();
    await clickButton('operations.logForward.add');

    await confirmModal();

    expect(mocks.save).not.toHaveBeenCalled();
    expect(
      [...openModal().querySelectorAll('.ant-form-item-explain-error')].map((error) =>
        error.textContent?.trim(),
      ),
    ).toEqual([
      'operations.logForward.nameRequired',
      'operations.logForward.logTypesRequired',
      'operations.logForward.brokersRequired',
      'operations.logForward.topicRequired',
    ]);
  });

  it('does not save a target without any log type', async () => {
    mocks.list.mockResolvedValue({ items: [target({ logTypes: [] })] });
    await mountPage();
    await clickButton('operations.common.edit');

    await confirmModal();

    expect(mocks.save).not.toHaveBeenCalled();
    expect(openModal().textContent).toContain('operations.logForward.logTypesRequired');
  });
});

describe('log forwarding resend', () => {
  it('sends the start time as RFC3339 with the browser offset and not in the future', async () => {
    await mountPage();
    (await moreEntry('operations.logForward.resend'))!.click();
    await flush();

    await confirmModal();

    expect(mocks.resend).toHaveBeenCalledTimes(1);
    const [{ from, id, logTypes }] = mocks.resend.mock.calls[0]!;
    expect(id).toBe('101');
    expect(logTypes).toEqual([]);
    expect(from).toMatch(RFC3339_WITH_OFFSET);
    expect(Date.parse(from)).toBeLessThanOrEqual(Date.now());
  });

  it('offers only the shared date shortcuts that are not in the future and sends the chosen one', async () => {
    await mountPage();
    (await moreEntry('operations.logForward.resend'))!.click();
    await flush();

    openModal()
      .querySelector<HTMLInputElement>('.ant-picker input')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();

    expect(document.querySelector('.ant-picker-dropdown .ant-picker-panel')).not.toBeNull();
    expect(
      [...document.querySelectorAll('.ant-picker-presets li')].map((item) =>
        item.textContent?.trim(),
      ),
    ).toEqual(['core.datePicker.yesterday', 'core.datePicker.today']);

    [...document.querySelectorAll<HTMLElement>('.ant-picker-presets li')]
      .find((item) => item.textContent?.trim() === 'core.datePicker.yesterday')!
      .click();
    await flush();
    await confirmModal();
    const [{ from }] = mocks.resend.mock.calls[0]!;
    expect(from).toMatch(RFC3339_WITH_OFFSET);
    expect(Date.now() - Date.parse(from)).toBeGreaterThan(23 * 60 * 60 * 1000);
  });
});
