import { createApp, h, nextTick, reactive, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

const editable = ref(true);
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: (field: string) => field === 'status' && editable.value }),
}));

import TableStatusSwitch from '../table-status-switch.vue';

const cleanups: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 4; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

function mountSwitch(request: (checked: boolean) => Promise<unknown>, checked = true) {
  const host = document.createElement('div');
  document.body.append(host);
  const props = reactive({ checked, disabled: false });
  const app = createApp({ render: () => h(TableStatusSwitch, { ...props, request }) });
  app.use(Antd);
  app.mount(host);
  cleanups.push(() => {
    app.unmount();
    host.remove();
  });
  const control = () => host.querySelector<HTMLButtonElement>('button.ant-switch')!;
  return { control, props };
}

function deferred() {
  let resolve!: () => void;
  let reject!: (error: Error) => void;
  const promise = new Promise<void>((done, fail) => {
    resolve = done;
    reject = fail;
  });
  return { promise, reject, resolve };
}

afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  editable.value = true;
});

describe('table status switch', () => {
  it('shows a small switch labelled enabled and disabled', async () => {
    const view = mountSwitch(vi.fn());
    const control = view.control();
    expect(control.classList).toContain('ant-switch-small');
    expect(control.classList).toContain('ant-switch-checked');
    expect(control.querySelector('.ant-switch-inner-checked')?.textContent).toBe(
      'operations.common.enabled',
    );
    expect(control.querySelector('.ant-switch-inner-unchecked')?.textContent).toBe(
      'operations.common.disabled',
    );
    view.props.checked = false;
    await nextTick();
    expect(view.control().classList).not.toContain('ant-switch-checked');
  });

  it('sends the new state once and spins until the request settles', async () => {
    const pending = deferred();
    const request = vi.fn(() => pending.promise);
    const view = mountSwitch(request);

    view.control().click();
    await flush();
    expect(request).toHaveBeenCalledExactlyOnceWith(false);
    expect(view.control().classList).toContain('ant-switch-loading');

    // 请求未返回前再点不会重复提交。
    view.control().click();
    await flush();
    expect(request).toHaveBeenCalledOnce();

    pending.resolve();
    await flush();
    expect(view.control().classList).not.toContain('ant-switch-loading');
  });

  it('stays on the saved state and can be retried when the request fails', async () => {
    const failed = deferred();
    const request = vi.fn(() => failed.promise);
    const view = mountSwitch(request);

    view.control().click();
    failed.reject(new Error('rejected'));
    await flush();
    expect(view.control().classList).not.toContain('ant-switch-loading');
    expect(view.control().classList).toContain('ant-switch-checked');

    request.mockResolvedValueOnce(undefined);
    view.control().click();
    await flush();
    expect(request).toHaveBeenCalledTimes(2);
  });

  it('cannot be switched without permission to edit the status or when disabled', async () => {
    const request = vi.fn(async () => undefined);
    editable.value = false;
    const view = mountSwitch(request);
    expect(view.control().disabled).toBe(true);
    view.control().click();
    await flush();
    expect(request).not.toHaveBeenCalled();

    editable.value = true;
    view.props.disabled = true;
    await nextTick();
    expect(view.control().disabled).toBe(true);
    view.control().click();
    await flush();
    expect(request).not.toHaveBeenCalled();
  });
});
