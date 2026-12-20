import type { IdentityRun } from '#/api/system/identity-source';

import { createApp, h, nextTick, ref } from 'vue';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import RunPreviewDialog from '../components/run-preview-dialog.vue';

const api = vi.hoisted(() => ({ apply: vi.fn(), items: vi.fn() }));
vi.mock('#/api/system/identity-source', () => ({
  applyIdentitySyncApi: api.apply,
  getIdentityItemsApi: api.items,
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));

function page(name: string, total = 1) {
  return { items: [{ id: name, name, action: 'create', objectType: 'user' }], total };
}

async function flush() {
  await nextTick();
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

let unmount: () => void;

function mountPreview() {
  const open = ref(false);
  const run = ref<IdentityRun>();
  const canApply = ref(true);
  const applied = vi.fn();
  const confirm = vi.spyOn(Modal, 'confirm').mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
  const app = createApp({
    render: () =>
      h(RunPreviewDialog, {
        canApply: canApply.value,
        dataOnly: false,
        onApplied: applied,
        'onUpdate:open': (value: boolean) => (open.value = value),
        open: open.value,
        run: run.value,
      }),
  });
  app.use(Antd);
  const host = document.createElement('div');
  document.body.append(host);
  app.mount(host);
  unmount = () => app.unmount();

  async function show(id: string) {
    run.value = {
      id,
      sourceId: '1',
      status: 'ready',
      mode: 'preview',
      errorMessage: '',
      createdAt: '',
      summary: {},
    };
    open.value = true;
    await flush();
  }
  return { applied, canApply, confirm, open, show };
}

function applyButton() {
  return document.querySelector<HTMLButtonElement>('.ant-modal-body .ant-btn-primary')!;
}

afterEach(() => {
  unmount();
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.resetAllMocks();
});

describe('identity sync preview', () => {
  it('ignores a late response after reopening and applies only the visible run', async () => {
    const first = Promise.withResolvers<ReturnType<typeof page>>();
    api.items.mockReturnValueOnce(first.promise).mockResolvedValueOnce(page('current-user'));
    const { applied, confirm, open, show } = mountPreview();
    await show('1');
    open.value = false;
    await flush();
    await show('2');
    first.resolve(page('previous-user'));
    await flush();
    expect(document.body.textContent).toContain('current-user');
    expect(document.body.textContent).not.toContain('previous-user');

    applyButton().click();
    await confirm.mock.calls[0]![0].onOk?.();
    expect(api.apply).toHaveBeenCalledExactlyOnceWith('2');
    expect(applied).toHaveBeenCalledExactlyOnceWith('1');
    expect(open.value).toBe(false);
  });

  it('clears old rows and blocks application during loading and after a failed request', async () => {
    const second = Promise.withResolvers<ReturnType<typeof page>>();
    api.items.mockResolvedValueOnce(page('previous-user')).mockReturnValueOnce(second.promise);
    const { confirm, open, show } = mountPreview();
    await show('1');
    open.value = false;
    await flush();
    await show('2');
    expect(document.body.textContent).not.toContain('previous-user');
    expect(applyButton().disabled).toBe(true);
    second.reject(new Error('timeout'));
    await flush();
    expect(applyButton().disabled).toBe(true);
    applyButton().click();
    expect(confirm).not.toHaveBeenCalled();
    expect(api.apply).not.toHaveBeenCalled();
  });

  it('invalidates a pending confirmation when the run or permissions change', async () => {
    api.items.mockResolvedValueOnce(page('first-user')).mockResolvedValueOnce(page('second-user'));
    const { canApply, confirm, show } = mountPreview();
    await show('1');
    applyButton().click();
    await show('2');
    await confirm.mock.calls[0]![0].onOk?.();
    expect(document.body.textContent).toContain('second-user');
    applyButton().click();
    canApply.value = false;
    await flush();
    await confirm.mock.calls[1]![0].onOk?.();
    expect(api.apply).not.toHaveBeenCalled();
  });

  it('reloads the first page when the page size changes and invalidates the previous confirmation', async () => {
    api.items.mockResolvedValueOnce(page('small', 125)).mockResolvedValueOnce(page('large', 125));
    const { confirm, show } = mountPreview();
    await show('1');
    applyButton().click();
    document
      .querySelector('.ant-pagination-options .ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }));
    await flush();
    const options = [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')];
    options.find((item) => item.textContent?.startsWith('50'))!.click();
    await flush();
    expect(api.items).toHaveBeenLastCalledWith({ runId: '1', page: 1, pageSize: 50 });
    expect(document.body.textContent).toContain('large');
    await confirm.mock.calls[0]![0].onOk?.();
    expect(api.apply).not.toHaveBeenCalled();
  });

  it('keeps the latest page when a previous page responds late', async () => {
    const second = Promise.withResolvers<ReturnType<typeof page>>();
    api.items
      .mockResolvedValueOnce(page('page-one', 45))
      .mockReturnValueOnce(second.promise)
      .mockResolvedValueOnce(page('page-three', 45));
    const { show } = mountPreview();
    await show('1');
    document.querySelector<HTMLElement>('.ant-pagination-item-2')!.click();
    await flush();
    expect(applyButton().disabled).toBe(true);
    document.querySelector<HTMLElement>('.ant-pagination-item-3')!.click();
    await flush();
    second.resolve(page('page-two', 45));
    await flush();
    expect(api.items).toHaveBeenLastCalledWith({ runId: '1', page: 3, pageSize: 20 });
    expect(document.body.textContent).toContain('page-three');
    expect(document.body.textContent).not.toContain('page-two');
    expect(applyButton().disabled).toBe(false);
  });
});
