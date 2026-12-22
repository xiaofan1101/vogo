import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import labels from '../../../locales/langs/zh-CN/api-management.json';
import APIRegistry from '../apis/index.vue';
import APIApps from '../apps/index.vue';
import APICallLogs from '../call-logs/index.vue';

const mocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  preferences: { app: { locale: 'zh-CN' } },
  push: vi.fn(),
  query: {} as Record<string, string>,
}));
vi.mock('#/api/request', () => ({ requestClient: { get: mocks.get, post: mocks.post } }));
// 状态标签和单选框读取字典选项，不计入页面接口的请求。
vi.mock('#/api/system/dict-data', () => ({
  getDictOptionsApi: vi.fn(async () => ({ items: {} })),
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('@vben/preferences', () => ({ preferences: mocks.preferences }));
vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/api-management/logs', query: mocks.query }),
  useRouter: () => ({ push: mocks.push }),
}));
// 语言包里有嵌套的编码（如 owners.tenant），按点分路径取。
function label(key: string): string {
  let value: unknown = labels;
  for (const part of key.split('.')) value = (value as Record<string, unknown> | undefined)?.[part];
  return typeof value === 'string' ? value : key;
}
vi.mock('#/locales', () => ({
  $t: (key: string) => (key.startsWith('api-management.') ? label(key.slice(15)) : key),
}));

const cleanup: (() => void)[] = [];
async function flush() {
  for (let index = 0; index < 3; index++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}
beforeEach(() => {
  mocks.get.mockReset().mockResolvedValue({ items: [], total: 0 });
  mocks.post.mockReset().mockResolvedValue({ id: '1', token: '' });
  mocks.push.mockReset();
  mocks.preferences.app.locale = 'zh-CN';
  mocks.query = {};
});
afterEach(() => {
  cleanup.splice(0).forEach((close) => close());
  document.body.innerHTML = '';
});

const pages = { apis: APIRegistry, apps: APIApps, logs: APICallLogs } as const;
async function mountPage(page: keyof typeof pages) {
  const errors: unknown[] = [];
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(pages[page]) });
  app.config.errorHandler = (error) => errors.push(error);
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return { errors, host };
}
function buttonByText(root: ParentNode, text: string) {
  return [...root.querySelectorAll<HTMLButtonElement>('button')].find((button) =>
    button.textContent?.includes(text),
  );
}
function getCalls(url: string) {
  return mocks.get.mock.calls.filter(([called]) => called === url);
}

describe('empty API management pages', () => {
  it.each([
    ['apis', labels.registerAPI],
    ['apps', labels.newApp],
  ] as const)(
    'keeps the %s page and its creation drawer usable when empty',
    async (page, create) => {
      const { errors, host } = await mountPage(page);
      expect(errors).toEqual([]);
      expect(host.querySelector('.ant-empty')).not.toBeNull();
      buttonByText(host, create)!.click();
      await flush();
      expect(errors).toEqual([]);
      expect(document.querySelector('.ant-drawer-body form')).not.toBeNull();
    },
  );
});

describe('aPI registrations', () => {
  const registration = {
    id: '9007199254740993',
    code: 'openapi:example:read',
    service: 'example',
    serviceName: '示例服务',
    name: '读取示例',
    nameZh: '读取示例',
    nameEn: 'Read example',
    method: 'GET',
    path: '/openapi/example',
    kind: 'read',
    credential: 'api',
    registered: true,
    enabled: true,
    status: 1,
    authMode: 'token',
    publicKey: '',
    remark: '',
    jobId: '0',
  };

  // 接口行的行键是编码，批量注销提交已注册记录的 ID；未注册的接口不能勾选。
  it('unregisters the selected registered APIs by record ID after confirmation', async () => {
    mocks.get.mockResolvedValue({
      items: [
        registration,
        { ...registration, id: '0', code: 'openapi:job:trigger', registered: false, status: 0 },
      ],
    });
    const { errors, host } = await mountPage('apis');
    const boxes = host.querySelectorAll<HTMLInputElement>('.ant-table-tbody .ant-checkbox-input');
    expect(boxes[1]!.disabled).toBe(true);
    host.querySelector<HTMLInputElement>('.ant-table-thead .ant-checkbox-input')!.click();
    await flush();
    const unregister = [...host.querySelectorAll<HTMLButtonElement>('button')].find(
      (button) => button.textContent?.trim() === labels.batchUnregister,
    )!;
    expect(unregister.disabled).toBe(false);
    unregister.click();
    await vi.waitFor(() =>
      expect(document.querySelector('.ant-popover .ant-btn-primary')).toBeTruthy(),
    );
    expect(mocks.post).not.toHaveBeenCalled();
    document.querySelector<HTMLButtonElement>('.ant-popover .ant-btn-primary')!.click();
    await vi.waitFor(() =>
      expect(mocks.post).toHaveBeenCalledExactlyOnceWith('/admin/open-api/apis/delete', {
        ids: [registration.id],
      }),
    );
    await flush();
    expect(mocks.get).toHaveBeenCalledTimes(2);
    expect(errors).toEqual([]);
  });

  // 接口分类和接口名称由服务端按界面语言翻译或选好，页面原样显示。
  it('shows the service and name the server chose and loads only the registry', async () => {
    mocks.get.mockResolvedValue({
      items: [{ ...registration, name: 'Read example', serviceName: 'Example service' }],
    });
    const { errors, host } = await mountPage('apis');
    expect(errors).toEqual([]);
    expect(mocks.get.mock.calls.map(([url]) => url)).toEqual(['/admin/open-api/apis']);
    expect(host.querySelector('.ant-table-thead')?.textContent).toContain(labels.service);
    const row = host.querySelector('.ant-table-tbody .ant-table-row')?.textContent ?? '';
    expect(row).toContain('Example service');
    expect(row).toContain('Read example');
  });

  it('explains the token header and idempotent request body for the job trigger API', async () => {
    const jobTrigger = {
      ...registration,
      code: 'openapi:job:trigger',
      method: 'POST',
      name: '触发任务',
      path: '/openapi/jobs/trigger',
    };
    mocks.get.mockResolvedValue({ items: [registration, jobTrigger] });
    const { host } = await mountPage('apis');
    const openDetails = async (code: string) => {
      const row = [...host.querySelectorAll('.ant-table-tbody .ant-table-row')].find((item) =>
        item.textContent?.includes(code),
      )!;
      [...row.querySelectorAll<HTMLButtonElement>('.table-row-actions button')]
        .find((button) => button.textContent?.includes(labels.details))!
        .click();
      await flush();
      return document.querySelector('.ant-drawer-body')?.textContent ?? '';
    };

    const readDetails = await openDetails('openapi:example:read');
    expect(readDetails).toContain('Authorization: Bearer <API Token>');
    expect(readDetails).not.toContain(labels.requestBody);
    document.querySelector<HTMLButtonElement>('.ant-drawer-close')!.click();
    await flush();

    const triggerDetails = await openDetails('openapi:job:trigger');
    expect(triggerDetails).toContain('/openapi/jobs/trigger');
    expect(triggerDetails).toContain('Authorization: Bearer <API Token>');
    expect(triggerDetails).toContain(labels.requestBody);
    expect(triggerDetails).toContain('"requestId": "external-request-001"');
    expect(triggerDetails).toContain(labels.requestIdHelp);
  });

  it('saves a registration without choosing a group', async () => {
    mocks.get.mockResolvedValue({ items: [registration] });
    const { errors, host } = await mountPage('apis');
    [...host.querySelectorAll<HTMLButtonElement>('.table-row-actions button')]
      .find((button) => button.textContent?.includes(labels.edit))!
      .click();
    await flush();
    expect(document.querySelector('.ant-drawer-body')?.textContent).not.toContain('分组');
    document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
    await flush();
    expect(errors).toEqual([]);
    expect(mocks.post).toHaveBeenCalledTimes(1);
    const [url, payload] = mocks.post.mock.calls[0]!;
    expect(url).toBe('/admin/open-api/apis/update');
    expect(payload).toMatchObject({ id: registration.id, code: registration.code, status: 1 });
    expect(payload).not.toHaveProperty('groupId');
  });
});

const app = {
  id: '9007199254740995',
  name: 'Partner app',
  description: '',
  ownerType: 'developer',
  developerId: '7',
  developerName: 'Partner',
  status: 'active',
  apiCodes: ['openapi:job:trigger'],
  pendingApiCodes: [],
  pendingReason: '',
  pendingAt: '',
  reviewRemark: '',
  reviewedAt: '',
  contactEmail: '',
  activeTokens: 1,
  lastUsedAt: '',
  remark: '',
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-01T00:00:00Z',
  jobId: '1',
  ipAllowlist: [],
  ipAllowlistRequired: false,
  rateLimitPerMinute: 6000,
  dailyQuota: 0,
};
const token = {
  id: '11',
  appId: app.id,
  name: 'Partner token',
  tokenKey: 'vk_0123456789abcdef',
  status: 1,
  state: 'active',
  expiresAt: '2027-12-01T00:00:00Z',
  lastUsedAt: '',
  createdAt: '2026-12-01T00:00:00Z',
  issuedByMember: true,
  remark: '',
};
function serveApp(ownerType: 'developer' | 'tenant', extra: Record<string, unknown> = {}) {
  mocks.get.mockImplementation(async (url: string) => {
    if (url in extra) return extra[url];
    if (url === '/admin/open-api/apps')
      return { items: [{ ...app, ownerType }], pendingCount: 0, total: 1 };
    if (url === '/admin/open-api/apps/detail') return { ...app, ownerType, developer: null };
    if (url === '/admin/open-api/app-tokens')
      return { items: [{ ...token, issuedByMember: ownerType === 'developer' }] };
    return { items: [] };
  });
}
async function openAppTab(
  ownerType: 'developer' | 'tenant',
  tab: string,
  extra: Record<string, unknown> = {},
) {
  serveApp(ownerType, extra);
  const { errors, host } = await mountPage('apps');
  buttonByText(host.querySelector('.table-row-actions')!, labels.details)!.click();
  await flush();
  [...document.querySelectorAll<HTMLElement>('.ant-drawer .ant-tabs-tab')]
    .find((item) => item.textContent?.includes(tab))!
    .click();
  await flush();
  return { drawer: document.querySelector<HTMLElement>('.ant-drawer-body')!, errors };
}

describe('app tokens', () => {
  // 开发者应用的 Token 明文只交给开发者本人：管理员不能签发、轮换，只能吊销。
  it('lets admins revoke but not issue or rotate tokens of developer apps', async () => {
    const { drawer, errors } = await openAppTab('developer', labels.tokens);
    expect(errors).toEqual([]);
    expect(drawer.textContent).toContain(labels.developerTokenRule);
    expect(drawer.textContent).toContain(labels.issuedByDeveloper);
    expect(buttonByText(drawer, labels.newToken)).toBeUndefined();
    expect(buttonByText(drawer, labels.rotate)).toBeUndefined();
    expect(buttonByText(drawer, labels.revoke)).toBeDefined();
  });

  // 轮换自有应用的 Token：默认旧 Token 过渡 24 小时，提交选中的过渡期和原来的到期时间。
  it('rotates an own app token with the chosen grace period', async () => {
    const { drawer } = await openAppTab('tenant', labels.tokens);
    expect(buttonByText(drawer, labels.newToken)).toBeDefined();
    mocks.post.mockResolvedValue({ token: 'vk_new_secret' });
    buttonByText(drawer, labels.rotate)!.click();
    await flush();
    const modal = document.querySelector<HTMLElement>('.ant-modal')!;
    expect(modal.textContent).toContain(labels.rotateHelp);
    expect(modal.textContent).toContain(labels.graces['24h']);
    // 两个汉字的按钮文字中间会被自动加空格，按主按钮找。
    modal.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    await vi.waitFor(() =>
      expect(mocks.post).toHaveBeenCalledWith('/admin/open-api/app-tokens/rotate', {
        expiresAt: '2027-12-01T00:00:00.000Z',
        grace: '24h',
        id: token.id,
      }),
    );
    await flush();
    // 新明文只展示一次，放在只读文本框里。
    await vi.waitFor(() =>
      expect(document.querySelector<HTMLTextAreaElement>('textarea.api-secret')?.value).toBe(
        'vk_new_secret',
      ),
    );
  });

  // 先开一个应用、Token 还没回来就换到另一个：前一个应用的 Token 后到时不能盖上去，否则会在这个应用里吊销别人的 Token。
  it('ignores tokens of the previously opened app that arrive late', async () => {
    serveApp('tenant');
    const serve = mocks.get.getMockImplementation()!;
    const second = { ...app, id: '12', name: 'Second app' };
    let answerFirst: (value: unknown) => void = () => {};
    mocks.get.mockImplementation(
      async (url: string, config: { params: { appId?: string; id?: string } }) => {
        if (url === '/admin/open-api/apps') return { items: [app, second], total: 2 };
        if (url === '/admin/open-api/app-tokens') {
          if (config.params.appId === second.id)
            return { items: [{ ...token, name: 'Second token' }] };
          return new Promise((resolve) => (answerFirst = resolve));
        }
        const result = await serve(url, config);
        return config?.params?.id === second.id ? { ...result, ...second } : result;
      },
    );
    const { host } = await mountPage('apps');
    for (const row of host.querySelectorAll('.table-row-actions')) {
      buttonByText(row, labels.details)!.click();
      await flush();
      if (row !== [...host.querySelectorAll('.table-row-actions')].at(-1))
        document.querySelector<HTMLElement>('.ant-drawer-close')!.click();
      await flush();
    }
    answerFirst({ items: [{ ...token, name: 'First token' }] });
    await flush();
    [...document.querySelectorAll<HTMLElement>('.ant-drawer .ant-tabs-tab')]
      .find((item) => item.textContent?.includes(labels.tokens))!
      .click();
    await flush();
    const drawer = document.querySelector<HTMLElement>('.ant-drawer-body')!;
    expect(drawer.textContent).toContain('Second token');
    expect(drawer.textContent).not.toContain('First token');
  });
});

describe('app usage', () => {
  it('loads the usage of the last 30 UTC days and adds up the results', async () => {
    const usage = [
      {
        statDate: '2026-12-21',
        appId: app.id,
        apiCode: 'openapi:job:trigger',
        total: 7,
        ok: 4,
        denied: 2,
        limited: 1,
        error: 0,
        avgDurationMs: 12,
      },
      {
        statDate: '2026-12-20',
        appId: app.id,
        apiCode: 'openapi:job:trigger',
        total: 3,
        ok: 3,
        denied: 0,
        limited: 0,
        error: 0,
        avgDurationMs: 9,
      },
    ];
    const { drawer, errors } = await openAppTab('tenant', labels.usage, {
      '/admin/open-api/usage': { items: usage },
    });
    expect(errors).toEqual([]);
    const [, config] = getCalls('/admin/open-api/usage')[0]!;
    const params = (config as { params: { appId: string; from: string; to: string } }).params;
    expect(params.appId).toBe(app.id);
    expect(params.from).toMatch(/^\d{4}-\d{2}-\d{2}$/);
    const statistics = [...drawer.querySelectorAll('.ant-statistic-content-value')].map((node) =>
      node.textContent?.replaceAll(',', ''),
    );
    expect(statistics).toEqual(['10', '7', '2', '1', '0']);
    buttonByText(drawer, labels.viewCallLogs)!.click();
    expect(mocks.push).toHaveBeenCalledWith({
      path: '/api-management/logs',
      query: { appId: app.id, appName: app.name },
    });
  });
});

describe('call logs', () => {
  const log = {
    id: '21',
    appId: app.id,
    appName: app.name,
    tokenKey: '',
    apiCode: 'openapi:job:trigger',
    method: 'GET',
    path: '/openapi/jobs/trigger',
    clientIp: '203.0.113.9',
    userAgent: '',
    httpStatus: 403,
    result: 'denied',
    reason: 'ip_not_allowed',
    durationMs: 2,
    traceId: 'trace-1',
    createdAt: '2026-12-21T08:00:00Z',
  };

  // 从应用详情进来只看这个应用；不选时间时不传，由后端默认查最近 24 小时；被拒原因显示成文字。
  it('filters by the app from the link and shows why calls were denied', async () => {
    mocks.query.appId = app.id;
    mocks.query.appName = app.name;
    mocks.get.mockImplementation(async (url: string) =>
      url === '/admin/open-api/call-logs' ? { items: [log], total: 1 } : { items: [] },
    );
    const { errors, host } = await mountPage('logs');
    expect(errors).toEqual([]);
    const calls = getCalls('/admin/open-api/call-logs');
    expect(calls).toHaveLength(1);
    const { params } = calls[0]![1] as { params: Record<string, unknown> };
    expect(params).toMatchObject({ appId: app.id, page: 1, pageSize: 20 });
    expect(params.from).toBeUndefined();
    expect(params.to).toBeUndefined();
    const row = host.querySelector('.ant-table-tbody .ant-table-row')?.textContent ?? '';
    expect(row).toContain(labels.denyReasons.ip_not_allowed);
    expect(row).toContain(labels.callResults.denied);
    expect(row).toContain(labels.publicCall);
  });
});
