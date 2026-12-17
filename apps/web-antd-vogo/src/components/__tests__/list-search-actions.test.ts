import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { expect, it, vi } from 'vitest';

import ListSearchActions from '../list-search-actions.vue';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));

it('only search submits the form and a pending refresh cannot be repeated', async () => {
  const host = document.createElement('div');
  document.body.append(host);
  const submit = vi.fn((event: Event) => event.preventDefault());
  const reset = vi.fn();
  const loading = ref(false);
  const refresh = vi.fn(() => {
    loading.value = true;
  });
  const app = createApp({
    render: () =>
      h('form', { onSubmit: submit }, [
        h(ListSearchActions, { loading: loading.value, onRefresh: refresh, onReset: reset }),
      ]),
  });
  app.use(Antd);
  app.mount(host);
  try {
    const buttons = host.querySelectorAll('button');
    buttons[0]!.click();
    buttons[1]!.click();
    buttons[2]!.click();
    await nextTick();
    buttons[2]!.click();
    expect(submit).toHaveBeenCalledTimes(1);
    expect(reset).toHaveBeenCalledTimes(1);
    expect(refresh).toHaveBeenCalledTimes(1);
  } finally {
    app.unmount();
    host.remove();
  }
});
