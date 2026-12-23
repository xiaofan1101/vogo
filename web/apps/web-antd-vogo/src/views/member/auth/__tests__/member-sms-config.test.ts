import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import labels from '../../../../locales/langs/zh-CN/member-auth.json';
import Configuration from '../index.vue';

const api = vi.hoisted(() => ({ config: vi.fn(), save: vi.fn(), manage: true }));
vi.mock('vue-router', () => ({ useRoute: () => ({ name: 'MemberAuth' }) }));
vi.mock('#/api/core/reference', () => ({ getReferenceOptionsApi: vi.fn() }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) =>
      codes.some(
        (code) =>
          code === 'member:sms-login:view' ||
          (api.manage && ['member:sms-login:manage', 'member:sms-login:status'].includes(code)),
      ),
  }),
}));
vi.mock('#/locales', () => ({
  $t: (key: string, values: Record<string, number | string> = {}) =>
    (labels[key.replace('member-auth.', '') as keyof typeof labels] || key).replaceAll(
      /\{(\w+)\}/g,
      (_, name) => String(values[name]),
    ),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () =>
        h('main', [
          slots.extra?.(),
          slots.summary?.(),
          slots.search?.(),
          slots.actions?.(),
          slots.default?.(),
        ]);
    },
  },
}));
vi.mock('#/api/member/auth', () => ({
  getMemberSMSConfigApi: api.config,
  updateMemberSMSConfigApi: api.save,
  getMemberAuthHealthApi: vi.fn(),
  retryMemberRevokeApi: vi.fn(),
  getMemberProvidersApi: vi.fn(),
  createMemberProviderApi: vi.fn(),
  updateMemberProviderApi: vi.fn(),
  getMemberAvailableAppsApi: vi.fn(),
  grantMemberAppApi: vi.fn(),
}));
vi.mock('#/api/notification-center/sms', () => ({ getSmsTemplateListApi: vi.fn() }));
vi.mock('#/api/system/dict-data', () => ({
  getDictOptionsApi: vi.fn(async () => ({ items: {} })),
}));
vi.mock('#/api/tenant/tenant', () => ({ getTenantListApi: vi.fn() }));

const savedConfig = {
  enabled: true,
  allowRegistration: false,
  templateId: '123',
  version: 9,
  allowedPrefixes: ['+86'],
  hourLimit: 5,
  dayLimit: 10,
  tenantDayLimit: 1000,
  codeExpireMinutes: 3,
  maxAttempts: 8,
  resendIntervalSeconds: 120,
};
const cleanup: (() => void)[] = [];
async function flush() {
  for (let n = 0; n < 4; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}
async function mount() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(Configuration) });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return host;
}
function button(host: ParentNode, label: string) {
  return [...host.querySelectorAll<HTMLButtonElement>('button')].find(
    (element) => element.textContent?.replaceAll(/\s/g, '') === label,
  );
}
function field(host: ParentNode, label: string) {
  const item = [...host.querySelectorAll('.ant-form-item')].find(
    (element) => element.querySelector('label')?.textContent === label,
  );
  expect(item, `field ${label}`).toBeDefined();
  return item!.querySelector<HTMLInputElement>('input')!;
}
beforeEach(() => {
  vi.clearAllMocks();
  api.manage = true;
  api.config.mockImplementation(async () => structuredClone(savedConfig));
  api.save.mockResolvedValue({});
});
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
});

describe('member SMS rules configuration', () => {
  it('loads tenant rules and saves edited values with the configuration version', async () => {
    const host = await mount();
    for (const [label, previous, value] of [
      [labels.codeExpireMinutes, '3', '2'],
      [labels.maxAttempts, '8', '7'],
      [labels.resendIntervalSeconds, '120', '90'],
    ]) {
      const input = field(host, label!);
      expect(input.value).toBe(previous);
      input.value = value!;
      input.dispatchEvent(new Event('input', { bubbles: true }));
      input.dispatchEvent(new Event('change', { bubbles: true }));
      await flush();
    }
    button(host, labels.save)!.click();
    await flush();
    expect(api.save).toHaveBeenCalledWith({
      ...savedConfig,
      codeExpireMinutes: 2,
      maxAttempts: 7,
      resendIntervalSeconds: 90,
    });
  });

  // 还没选模板时后端返回 0：显示为空，不能把 0 当成记录去查名称。
  it('shows an unselected template as empty', async () => {
    api.config.mockResolvedValue({ ...savedConfig, templateId: '0' });
    const host = await mount();
    expect(field(host, labels.template).value).toBe('');
    button(host, labels.save)!.click();
    await flush();
    expect(api.save).toHaveBeenCalledWith({ ...savedConfig, templateId: '0' });
  });

  it('uses tenant values in the rules help instead of fixed defaults', async () => {
    const host = await mount();
    button(host, labels.smsHelp)!.click();
    await flush();
    expect(document.body.textContent).toContain('验证码 3 分钟内有效，每条最多验证 8 次。');
    expect(document.body.textContent).toContain('重新发送至少间隔 120 秒');
    expect(document.body.textContent).toContain(labels.smsLogHint);
  });

  it('keeps all three rules read only without management permission', async () => {
    api.manage = false;
    const host = await mount();
    for (const label of [
      labels.codeExpireMinutes,
      labels.maxAttempts,
      labels.resendIntervalSeconds,
    ]) {
      expect(field(host, label).disabled).toBe(true);
    }
    expect(button(host, labels.save)).toBeUndefined();
    expect(api.save).not.toHaveBeenCalled();
  });
});
