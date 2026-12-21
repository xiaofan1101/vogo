import { message, Modal } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { requestClient } from '#/api/request';

const push = vi.hoisted(() => vi.fn());
vi.mock('#/router', () => ({ router: { push } }));
vi.mock('#/store', () => ({ useAuthStore: () => ({}) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/stores', () => ({ useAccessStore: () => ({ browserSession: 'session' }) }));
vi.mock('#/composables/use-field-access', () => ({
  fieldAwarePayload: (_method: string, _url: string, data: unknown) => data,
}));

async function rejectStepUp(reason: string, text: string) {
  const response = { status: 403, data: { code: 30_011, reason, message: text } };
  const adapter = vi.fn(async () => {
    throw Object.assign(new Error('Forbidden'), { response });
  });
  await expect(requestClient.post('/admin/user/security', {}, { adapter })).rejects.toBeDefined();
  expect(adapter).toHaveBeenCalledOnce();
}

afterEach(async () => {
  Modal.destroyAll();
  message.destroy();
  // destroyAll 会先播放退出动画，等弹窗卸载后再让下一条用例检查页面。
  await vi.waitUntil(() => !document.querySelector('[role="dialog"]'), { timeout: 5000 });
  vi.clearAllMocks();
});

describe('operator verification readiness', () => {
  it('offers enrollment on an unbound account and opens the security tab', async () => {
    await rejectStepUp('auth.step_up_mfa_not_enabled', 'Enable MFA first');
    await vi.waitFor(() => expect(document.body.textContent).toContain('Enable MFA first'));
    const ok = document.querySelector<HTMLButtonElement>(
      '.ant-modal-confirm-btns .ant-btn-primary',
    )!;
    expect(ok.textContent).toContain('security.enableMfa');
    expect(document.querySelector('.ant-message-error')).toBeNull();
    ok.click();
    await vi.waitFor(() =>
      expect(push).toHaveBeenCalledWith({ path: '/profile', query: { tab: 'security' } }),
    );
  });
  it('shows the server message without an enrollment action if unavailable', async () => {
    await rejectStepUp('auth.mfa_unavailable', 'MFA temporarily unavailable');
    await vi.waitFor(() =>
      expect(document.querySelector('.ant-message-error')?.textContent).toContain(
        'MFA temporarily unavailable',
      ),
    );
    expect(document.querySelector('[role="dialog"]')).toBeNull();
    expect(push).not.toHaveBeenCalled();
  });
});
