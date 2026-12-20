import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import labels from '../../../locales/langs/zh-CN/api-management.json';
import APIManagement from '../management.vue';

const mocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  preferences: { app: { locale: 'zh-CN' } },
}));
vi.mock('#/api/request', () => ({ requestClient: { get: mocks.get, post: mocks.post } }));
// 状态标签和单选框读取字典选项，不计入页面接口的请求。
vi.mock('#/api/system/dict-data', () => ({
  getDictOptionsApi: vi.fn(async () => ({ items: {} })),
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('@vben/preferences', () => ({ preferences: mocks.preferences }));
vi.mock('#/locales', () => ({
  $t: (key: string) => labels[key.replace('api-management.', '') as keyof typeof labels] || key,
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
  mocks.preferences.app.locale = 'zh-CN';
});
afterEach(() => {
  cleanup.splice(0).forEach((close) => close());
  document.body.innerHTML = '';
});

// 按菜单路径挂载对应的页面：接口和令牌两个菜单共用 management.vue，传入不同的 mode。
async function mountPage(path: string) {
  const mode = path.endsWith('/tokens') ? 'tokens' : 'apis';
  const errors: unknown[] = [];
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(APIManagement, { mode }) });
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

// 「注册接口」「创建 Token」在外框筛选栏右侧的列表操作里，按按钮文字找。
function createButton(host: HTMLElement, mode: 'apis' | 'tokens') {
  const label = mode === 'apis' ? labels.registerAPI : labels.newToken;
  return [...host.querySelectorAll<HTMLButtonElement>('button')].find((button) =>
    button.textContent?.includes(label),
  )!;
}

describe('empty API management pages', () => {
  it.each(['apis', 'tokens'] as const)(
    'keeps the %s page and creation drawer usable with the current empty array response',
    async (mode) => {
      const { errors, host } = await mountPage(`/api-management/${mode}`);
      expect(errors).toEqual([]);
      expect(host.querySelector('h1')?.textContent).toBe(labels[mode]);
      expect(host.querySelector('.ant-empty')).not.toBeNull();
      createButton(host, mode).click();
      await flush();
      expect(errors).toEqual([]);
      expect(document.querySelector('.ant-drawer-body form')).not.toBeNull();
    },
  );
});

describe('aPI registrations', () => {
  const registration = {
    id: '9007199254740993',
    code: 'openapi:config:read',
    service: 'config',
    serviceName: '配置中心',
    name: '读取配置',
    nameZh: '读取配置',
    nameEn: 'Read configuration',
    method: 'GET',
    path: '/openapi/config',
    kind: 'read',
    credential: 'api',
    registered: true,
    enabled: true,
    status: 1,
    authMode: 'token',
    publicKey: '',
    remark: '',
    configAppId: '0',
    configEnvironmentId: '0',
    namespaceScopes: [],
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
    const { errors, host } = await mountPage('/api-management/apis');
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
      items: [{ ...registration, name: 'Read configuration', serviceName: 'Configuration center' }],
    });
    const { errors, host } = await mountPage('/api-management/apis');
    expect(errors).toEqual([]);
    expect(mocks.get.mock.calls.map(([url]) => url)).toEqual(['/admin/open-api/apis']);
    expect(host.querySelector('.ant-table-thead')?.textContent).toContain(labels.service);
    const row = host.querySelector('.ant-table-tbody .ant-table-row')?.textContent ?? '';
    expect(row).toContain('Configuration center');
    expect(row).toContain('Read configuration');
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
    const { host } = await mountPage('/api-management/apis');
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

    const readDetails = await openDetails('openapi:config:read');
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
    const { errors, host } = await mountPage('/api-management/apis');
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

describe('token expiry', () => {
  async function openTokenDrawer() {
    const { host } = await mountPage('/api-management/tokens');
    createButton(host, 'tokens').click();
    await flush();
  }
  const expiryField = () =>
    [...document.querySelectorAll('.ant-drawer-body .ant-form-item')].find((item) =>
      item.textContent?.includes(labels.expiresAt),
    )!;

  // 过期时间要明确选择：默认永不过期；选择指定时间后必须选一个时间，不能留空当成永久。
  it('defaults to never expiring and requires a time once a set expiry is chosen', async () => {
    await openTokenDrawer();
    expect(expiryField().textContent).toContain(labels.neverExpires);
    expect(expiryField().querySelector('.ant-picker')).toBeNull();

    const option = [...expiryField().querySelectorAll('.ant-segmented-item')].find((item) =>
      item.textContent?.includes(labels.expiresAtTime),
    )!;
    option.querySelector<HTMLInputElement>('input')!.click();
    await flush();
    expect(expiryField().querySelector('.ant-picker')).not.toBeNull();

    document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
    await flush();
    expect(expiryField().textContent).toContain(labels.expiryRequired);
    expect(mocks.post).not.toHaveBeenCalled();
  });
});
