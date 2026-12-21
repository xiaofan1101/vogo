import type { MockInstance } from 'vitest';

import type { Component } from 'vue';

import { createApp, h, nextTick, reactive } from 'vue';

import Antd, { message } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import ItemEditor from '../components/item-editor.vue';
import NamespaceEditor from '../components/namespace-editor.vue';
import PublishDialog from '../components/publish-dialog.vue';
import SyncDialog from '../components/sync-dialog.vue';

const api = vi.hoisted(() => ({
  item: vi.fn(),
  namespace: vi.fn(),
  publish: vi.fn(),
  targets: vi.fn(),
  sync: vi.fn(),
}));
vi.mock('#/api/config-center', () => ({
  createConfigItemApi: api.item,
  updateConfigItemApi: api.item,
  createConfigNamespaceApi: api.namespace,
  updateConfigNamespaceApi: api.namespace,
  publishConfigApi: api.publish,
  getConfigItemSyncTargetsApi: api.targets,
  syncConfigItemsApi: api.sync,
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));

const cleanup: (() => void)[] = [];
async function flush() {
  for (let n = 0; n < 4; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}
// 像父页面一样通过 v-model:open 和 record 打开组件。
async function mount(component: Component, props: Record<string, unknown>) {
  const host = document.createElement('div');
  document.body.append(host);
  const state = reactive<{ open: boolean; record?: unknown }>({ open: false });
  const app = createApp({
    render: () =>
      h(component, {
        ...props,
        open: state.open,
        record: state.record,
        'onUpdate:open': (value: boolean) => (state.open = value),
      }),
  });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return {
    async open(record?: unknown) {
      state.record = record;
      state.open = true;
      await flush();
    },
  };
}
async function confirm() {
  document
    .querySelector<HTMLButtonElement>(
      ':is(.ant-modal-footer, .ant-drawer-footer) .ant-btn-primary',
    )!
    .click();
  await flush();
}
let messageSuccess: MockInstance<typeof message.success>;
beforeEach(() => {
  vi.clearAllMocks();
  messageSuccess = vi.spyOn(message, 'success');
  api.item.mockResolvedValue({ id: '601' });
  api.namespace.mockResolvedValue({ id: '401' });
  api.publish.mockResolvedValue({ status: 'pending' });
  api.sync.mockResolvedValue({ targetCount: 1, changedCount: 1 });
  api.targets.mockResolvedValue({
    items: [
      {
        available: true,
        environmentId: '202',
        clusterId: '302',
        environmentCode: 'PRO',
        clusterName: 'default',
        namespaceExists: false,
      },
    ],
  });
});
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
});

describe('configuration editor context boundaries', () => {
  it('creates a namespace in the selected cluster', async () => {
    const reload = vi.fn();
    const vm = await mount(NamespaceEditor, {
      cluster: { id: '301' },
      parentLabel: 'app/DEV/default',
      reload,
    });
    await vm.open({ name: 'application', format: 'properties' });
    await flush();
    await confirm();
    expect(api.namespace).toHaveBeenCalledWith(
      expect.objectContaining({ clusterId: '301', name: 'application' }),
    );
    expect(api.namespace.mock.calls[0]![0]).not.toHaveProperty('appId');
    expect(reload).toHaveBeenCalledOnce();
  });

  it('does not save a namespace without a cluster', async () => {
    const warning = vi.spyOn(message, 'warning');
    const vm = await mount(NamespaceEditor, { parentLabel: '', reload: vi.fn() });
    await vm.open();
    await confirm();
    expect(api.namespace).not.toHaveBeenCalled();
    expect(warning).toHaveBeenCalledWith('config-center.config.selectContext');
  });

  it('preserves a secret without sending the masked display value back as a replacement', async () => {
    const vm = await mount(ItemEditor, {
      namespace: { id: '401', format: 'properties' },
      reload: vi.fn(),
    });
    await vm.open({ id: '601', key: 'runtime.secret', isSecret: true, value: '******' });
    await flush();
    expect(document.querySelector<HTMLTextAreaElement>('textarea')?.value).toBe('');
    await confirm();
    expect(api.item).toHaveBeenCalledWith(
      expect.objectContaining({ id: '601', namespaceId: '401', keepSecret: true, value: '' }),
    );
  });

  it('publishes the current namespace draft version and retains approval messaging', async () => {
    const reload = vi.fn();
    const vm = await mount(PublishDialog, {
      namespace: { id: '401', draftVersion: 7, currentReleaseId: '501' },
      requireApproval: true,
      reload,
    });
    await vm.open();
    await flush();
    const title = document.querySelector<HTMLInputElement>('.ant-drawer-body input')!;
    title.value = 'Reviewed release';
    title.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    expect(document.body.textContent).toContain('approvalRequiredTip');
    await confirm();
    expect(api.publish).toHaveBeenCalledWith(
      expect.objectContaining({
        namespaceId: '401',
        expectedDraftVersion: 7,
        title: 'Reviewed release',
        releaseType: 'normal',
      }),
    );
    expect(messageSuccess).toHaveBeenCalledWith('config-center.config.submittedForApproval');
    expect(reload).toHaveBeenCalledOnce();
  });

  it('starts the publish form empty every time it opens', async () => {
    api.publish.mockResolvedValue({ status: 'published' });
    const vm = await mount(PublishDialog, {
      namespace: { id: '401', draftVersion: 7, currentReleaseId: '501' },
      reload: vi.fn(),
    });
    await vm.open();
    const title = document.querySelector<HTMLInputElement>('.ant-drawer-body input')!;
    title.value = 'Last release';
    title.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    await confirm();

    await vm.open();
    expect(document.querySelector<HTMLInputElement>('.ant-drawer-body input')!.value).toBe('');
  });

  it('syncs only selected items to chosen targets and never publishes', async () => {
    const vm = await mount(SyncDialog, {
      namespace: { id: '401', name: 'application' },
      parentLabel: 'app/DEV/default',
      itemCount: 5,
      selectedIds: ['601'],
    });
    await vm.open();
    await flush();
    document.querySelector<HTMLInputElement>('.sync-target-list input[type="checkbox"]')!.click();
    await flush();
    await confirm();
    expect(api.sync).toHaveBeenCalledWith({
      sourceNamespaceId: '401',
      itemIds: ['601'],
      targetClusterIds: ['302'],
      strategy: 'cover',
    });
    expect(api.publish).not.toHaveBeenCalled();
  });
});
