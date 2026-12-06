import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import PaymentConfig from '../tenant/payment-config/index.vue';

const api = vi.hoisted(() => ({ list: vi.fn() }));
vi.mock('#/api/platform/commerce', () => ({
  getCommercePaymentConfigApi: api.list,
  saveCommercePaymentConfigApi: vi.fn(),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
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

const cleanup: (() => void)[] = [];

async function flush() {
  for (let index = 0; index < 4; index++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
});

function provider(code: string, typeName: string, name: string) {
  return { code, enabled: code === 'offline', manualConfirm: code === 'offline', name, typeName };
}

describe('payment config tabs', () => {
  // 页签是渠道类型名，由后端按界面语言翻译后返回；「渠道名称」是平台填写、给客户看的名称，照原样显示在输入框里。
  it('labels each tab by the translated channel type and keeps the editable channel name as entered', async () => {
    api.list.mockResolvedValue({
      items: [
        provider('alipay', 'Alipay', '支付宝'),
        provider('offline', 'Offline payment', '对公转账'),
      ],
    });
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp({ render: () => h(PaymentConfig) });
    app.use(Antd);
    app.directive('access', {});
    app.mount(host);
    cleanup.push(() => app.unmount());
    await flush();

    const tabs = [...host.querySelectorAll('.ant-tabs-tab')].map((tab) => tab.textContent?.trim());
    expect(tabs).toEqual(['Alipay', 'Offline payment']);
    expect(host.querySelector<HTMLInputElement>('.ant-form input')?.value).toBe('支付宝');
  });
});
