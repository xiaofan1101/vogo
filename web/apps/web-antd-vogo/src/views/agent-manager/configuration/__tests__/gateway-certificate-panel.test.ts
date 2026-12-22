import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import GatewayCertificatePanel from '../components/gateway-certificate-panel.vue';

const api = vi.hoisted(() => ({ status: vi.fn() }));
vi.mock('#/api/agent-manager', () => ({
  getPlatformGatewayCertificateApi: api.status,
  updatePlatformGatewayCertificateApi: vi.fn(),
}));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key} ${Object.values(params).join('/')}` : key,
}));

const cleanup: (() => void)[] = [];
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

async function expiryNotice(daysLeft: number) {
  api.status.mockResolvedValue({
    configured: true,
    notAfter: new Date(Date.now() + daysLeft * 24 * 60 * 60 * 1000).toISOString(),
    ready: true,
    running: true,
  });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(GatewayCertificatePanel) });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
  return host.querySelector('[data-test="gateway-certificate-expiry"]')?.textContent?.trim();
}

describe('gateway certificate panel', () => {
  it('warns before the certificate expires and after it has', async () => {
    expect(await expiryNotice(31.5)).toBeUndefined();
    expect(await expiryNotice(6.5)).toBe('agent-manager.gatewayCertificate.expiringNotice 7');
    expect(await expiryNotice(-1)).toBe('agent-manager.gatewayCertificate.expiredNotice');
  });
});
