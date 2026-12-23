import { createApp, h, nextTick, reactive } from 'vue';

import Antd from 'ant-design-vue';
import { expect, it, vi } from 'vitest';

import ListPagination from '../list-pagination.vue';

vi.mock('#/locales', () => ({
  $t: (key: string, params?: { total: string }) =>
    key === 'page.list.total' ? `共 ${params?.total} 条` : key,
}));

it('keeps the total when a standalone pager hides its controls and forwards page changes', async () => {
  const host = document.createElement('div');
  const state = reactive({ total: 0, pageSize: 10, loading: true, hideOnSinglePage: true });
  const onChange = vi.fn();
  const app = createApp({ render: () => h(ListPagination, { ...state, onChange }) });
  app.use(Antd);
  app.mount(host);
  try {
    expect(host.textContent).toBe('');
    state.loading = false;
    await nextTick();
    expect(host.textContent).toBe('共 0 条');
    state.total = 8;
    await nextTick();
    expect(host.textContent).toBe('共 8 条');
    expect(host.querySelector('.ant-pagination')).toBeNull();
    state.total = 11;
    await nextTick();
    expect(host.querySelector('.ant-pagination-total-text')?.textContent).toBe('共 11 条');
    expect(host.querySelector('.ant-pagination-options-size-changer')).not.toBeNull();
    host.querySelector<HTMLElement>('.ant-pagination-item-2')!.click();
    expect(onChange).toHaveBeenCalledWith(2, 10);
    // 页码条放不下全部页码时才给「跳至某页」。
    expect(host.querySelector('.ant-pagination-options-quick-jumper')).toBeNull();
    state.total = 101;
    await nextTick();
    expect(host.querySelector('.ant-pagination-options-quick-jumper')).not.toBeNull();
  } finally {
    app.unmount();
  }
});
