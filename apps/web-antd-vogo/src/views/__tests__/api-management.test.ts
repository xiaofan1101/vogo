import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import labels from '../../locales/langs/zh-CN/api-management.json';
import APIManagement from '../api-management/index.vue';

const mocks = vi.hoisted(() => ({
  get: vi.fn(),
  route: { path: '/api-management/groups' },
}));
vi.mock('#/api/request', () => ({ requestClient: { get: mocks.get } }));
vi.mock('vue-router', () => ({ useRoute: () => mocks.route }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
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
  mocks.get.mockReset().mockResolvedValue({ items: null, total: 0 });
});
afterEach(() => {
  cleanup.splice(0).forEach((close) => close());
  document.body.innerHTML = '';
});

describe('empty API management pages', () => {
  it.each(['groups', 'apis', 'tokens'] as const)(
    'keeps the %s page and creation drawer usable when an older server returns null items',
    async (mode) => {
      mocks.route.path = `/api-management/${mode}`;
      const errors: unknown[] = [];
      const host = document.createElement('div');
      document.body.append(host);
      const app = createApp({ render: () => h(APIManagement) });
      app.config.errorHandler = (error) => errors.push(error);
      app.use(Antd);
      app.mount(host);
      cleanup.push(() => {
        app.unmount();
        host.remove();
      });
      await flush();
      expect(errors).toEqual([]);
      expect(host.querySelector('h1')?.textContent).toBe(labels[mode]);
      expect(host.querySelector('.ant-empty')).not.toBeNull();
      host.querySelector<HTMLButtonElement>('.api-actions .ant-btn-primary')!.click();
      await flush();
      expect(errors).toEqual([]);
      expect(document.querySelector('.ant-drawer-body form')).not.toBeNull();
      if (mode === 'apis') expect(document.body.textContent).toContain(labels.createGroupFirst);
    },
  );
});
