import type { Slots } from 'vue';

import type { ConfigCenterApi } from '#/api/config-center';

import { createApp, h, nextTick } from 'vue';
import { createMemoryHistory, createRouter, RouterView } from 'vue-router';

import { getTabKey } from '@vben/stores';

import Antd, { message, Modal } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import configCenterRoutes from '#/router/routes/modules/config-center';

const api = vi.hoisted(() => ({
  apps: vi.fn(),
  clusters: vi.fn(),
  deleteApp: vi.fn(),
  deleteNamespace: vi.fn(),
  environments: vi.fn(),
  items: vi.fn(),
  links: vi.fn(),
  namespaces: vi.fn(),
  publicNamespaces: vi.fn(),
  saveApp: vi.fn(),
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/components/table-batch-actions.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/table-status-switch.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    props: { title: { default: '', type: String } },
    setup(props: { title: string }, { slots }: { slots: Slots }) {
      return () =>
        h('main', [
          h('h1', props.title),
          slots.extra?.(),
          slots.batch?.(),
          slots.actions?.(),
          slots.default?.(),
        ]);
    },
  },
}));
vi.mock('#/api/config-center', () => ({
  deleteConfigAppApi: api.deleteApp,
  deleteConfigClusterApi: vi.fn(),
  deleteConfigEnvironmentApi: vi.fn(),
  deleteConfigItemsApi: vi.fn(),
  deleteConfigNamespaceApi: api.deleteNamespace,
  deleteNamespaceLinkApi: vi.fn(),
  exportConfigItemsApi: vi.fn(),
  getConfigAppsApi: api.apps,
  getConfigClustersApi: api.clusters,
  getConfigEnvironmentsApi: api.environments,
  getConfigItemSyncTargetsApi: vi.fn(),
  getConfigItemsApi: api.items,
  getConfigNamespacesApi: api.namespaces,
  getNamespaceLinksApi: api.links,
  getPublicNamespacesApi: api.publicNamespaces,
  importConfigItemsApi: vi.fn(),
  publishConfigApi: vi.fn(),
  createConfigAppApi: api.saveApp,
  updateConfigAppApi: api.saveApp,
  createConfigClusterApi: vi.fn(),
  updateConfigClusterApi: vi.fn(),
  createConfigEnvironmentApi: vi.fn(),
  updateConfigEnvironmentApi: vi.fn(),
  createConfigItemApi: vi.fn(),
  updateConfigItemApi: vi.fn(),
  createConfigNamespaceApi: vi.fn(),
  updateConfigNamespaceApi: vi.fn(),
  createNamespaceLinkApi: vi.fn(),
  updateNamespaceLinkApi: vi.fn(),
  searchConfigItemsApi: vi.fn(),
  setConfigAppStatusApi: vi.fn(),
  setConfigItemStatusApi: vi.fn(),
  syncConfigItemsApi: vi.fn(),
}));

function appOf(id: string, name: string): ConfigCenterApi.App {
  return {
    appId: name.toLowerCase(),
    createdAt: '',
    createdBy: '0',
    createdByName: '',
    description: '',
    id,
    name,
    owner: '',
    status: 1,
    updatedAt: '',
    updatedBy: '0',
    updatedByName: '',
  };
}

const billing = appOf('101', 'Billing');
const orders = appOf('102', 'Orders');
const namespace: ConfigCenterApi.Namespace = {
  appId: '101',
  clusterId: '301',
  currentGrayReleaseId: '0',
  currentReleaseId: '0',
  draftVersion: 1,
  format: 'properties',
  hasDraftChanges: false,
  id: '401',
  isPublic: false,
  name: 'application',
  publishedVersion: 0,
  remark: '',
  status: 1,
  updatedAt: '',
};

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountConfigCenter(path = '/config-center/config') {
  const router = createRouter({ history: createMemoryHistory(), routes: configCenterRoutes });
  await router.push(path);
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(RouterView) });
  app.directive('access', {});
  app.use(router).use(Antd).mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return { host, router };
}

function buttonByText(text: string, root: ParentNode = document) {
  return [...root.querySelectorAll<HTMLButtonElement>('button')].find(
    (button) => button.textContent?.trim() === text,
  );
}

async function click(target: HTMLElement | undefined) {
  expect(target).toBeDefined();
  target!.click();
  await flush();
}

function catalogRow(name: string) {
  return [...document.querySelectorAll<HTMLElement>('.app-catalog .ant-table-row')].find((row) =>
    row.textContent?.includes(name),
  );
}

beforeEach(() => {
  api.apps.mockResolvedValue({ items: [billing, orders], total: 2 });
  api.environments.mockResolvedValue({
    items: [
      {
        appId: '101',
        code: 'DEV',
        id: '201',
        name: 'Dev',
        requireApproval: false,
        sort: 0,
        status: 1,
      },
    ],
  });
  api.clusters.mockResolvedValue({
    items: [
      {
        code: 'default',
        dataCenter: '',
        environmentId: '201',
        id: '301',
        name: 'default',
        sort: 0,
        status: 1,
      },
    ],
  });
  api.namespaces.mockResolvedValue({ items: [namespace] });
  api.links.mockResolvedValue({ items: [] });
  api.items.mockResolvedValue({ items: [], total: 0 });
  api.publicNamespaces.mockResolvedValue({ items: [] });
  vi.spyOn(message, 'success').mockImplementation(() => ({}) as never);
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('config center application catalog', () => {
  it('can open an application beyond the first 200 catalog entries', async () => {
    const items = Array.from({ length: 200 }, (_, i) => appOf(String(1000 + i), `App${i}`));
    api.apps
      .mockResolvedValueOnce({ items, total: 201 })
      .mockResolvedValueOnce({ items: [orders], total: 201 });
    const { host } = await mountConfigCenter();
    await click(
      host.querySelector<HTMLElement>('.app-catalog .ant-pagination-item-21') ?? undefined,
    );
    expect(catalogRow('Orders')).toBeDefined();
    await click(catalogRow('Orders'));
    expect(host.querySelector('.app-workspace h2')?.textContent).toBe('Orders');
  });

  it('lists applications first and enters one application workspace from its row', async () => {
    const { host, router } = await mountConfigCenter();
    expect(host.querySelector('h1')?.textContent).toBe('config-center.config.applications');
    expect(buttonByText('config-center.config.createApplication')).toBeDefined();
    expect(host.querySelector('.app-workspace')).toBeNull();
    expect(api.environments).not.toHaveBeenCalled();

    await click(catalogRow('Orders'));

    expect(router.currentRoute.value.query).toEqual({ appId: '102' });
    expect(api.environments).toHaveBeenCalledWith('102');
    expect(host.querySelector('.app-catalog')).toBeNull();
    expect(host.querySelector('.app-workspace h2')?.textContent).toBe('Orders');
  });

  it('enters the workspace from the explicit enter action', async () => {
    const { host, router } = await mountConfigCenter();

    await click(buttonByText('config-center.config.enterConfiguration', catalogRow('Billing')));

    expect(router.currentRoute.value.query).toEqual({ appId: '101' });
    expect(host.querySelector('.app-workspace h2')?.textContent).toBe('Billing');
  });

  it('edits an application from the catalog without entering it', async () => {
    const { host, router } = await mountConfigCenter();

    await click(buttonByText('config-center.common.edit', catalogRow('Billing')));

    expect(document.querySelector('.ant-modal-title')?.textContent).toBe(
      'config-center.config.editApplication',
    );
    expect(router.currentRoute.value.query).toEqual({});
    expect(host.querySelector('.app-catalog')).not.toBeNull();
  });

  it('opens the workspace named in the route and falls back to the catalog for unknown applications', async () => {
    const opened = await mountConfigCenter('/config-center/config?appId=101');
    expect(opened.host.querySelector('.app-workspace h2')?.textContent).toBe('Billing');
    cleanup.splice(0).forEach((dispose) => dispose());

    const missing = await mountConfigCenter('/config-center/config?appId=999');
    expect(missing.router.currentRoute.value.query).toEqual({});
    expect(missing.host.querySelector('.app-catalog')).not.toBeNull();
  });

  it('enters the workspace of a newly created first application', async () => {
    api.apps.mockResolvedValueOnce({ items: [], total: 0 });
    api.apps.mockResolvedValue({ items: [billing], total: 1 });
    api.saveApp.mockResolvedValue({ id: '101' });
    const { host, router } = await mountConfigCenter();

    await click(buttonByText('config-center.config.createFirstApplication'));
    await click(document.querySelector<HTMLElement>('.ant-modal-footer .ant-btn-primary')!);

    expect(api.saveApp).toHaveBeenCalledTimes(1);
    expect(router.currentRoute.value.query).toEqual({ appId: '101' });
    expect(host.querySelector('.app-workspace h2')?.textContent).toBe('Billing');
  });
});

describe('config center application workspace', () => {
  it('keeps the catalog and every application workspace in one tab', async () => {
    const { router } = await mountConfigCenter();
    const catalogTab = getTabKey(router.currentRoute.value);

    await click(catalogRow('Billing'));
    expect(router.currentRoute.value.query).toEqual({ appId: '101' });
    expect(getTabKey(router.currentRoute.value)).toBe(catalogTab);

    await router.push('/config-center/config?appId=102');
    await flush();
    expect(getTabKey(router.currentRoute.value)).toBe(catalogTab);
  });

  it('separates application actions from namespace actions', async () => {
    const { host } = await mountConfigCenter('/config-center/config?appId=101');
    const heading = host.querySelector<HTMLElement>('.workspace-heading')!;
    const namespacePane = host.querySelector<HTMLElement>('.namespace-pane')!;
    expect(
      heading.querySelector('[title="config-center.config.backToApplications"]'),
    ).not.toBeNull();
    expect(buttonByText('config-center.config.environmentsClusters', heading)).toBeDefined();
    expect(buttonByText('config-center.config.createNamespace', heading)).toBeUndefined();
    expect(buttonByText('config-center.config.createNamespace', namespacePane)).toBeDefined();
    expect(host.querySelector('.config-content')?.textContent).toContain(
      'config-center.config.addFirstConfig',
    );
    vi.spyOn(Modal, 'confirm').mockImplementation((config) => {
      void config.onOk?.();
      return { destroy: vi.fn(), update: vi.fn() };
    });

    await click(host.querySelector<HTMLElement>('.delete-namespace-action')!);

    expect(api.deleteNamespace).toHaveBeenCalledWith('401');
    expect(api.deleteApp).not.toHaveBeenCalled();
    expect(host.querySelector('.app-workspace h2')?.textContent).toBe('Billing');
  });

  it('guides an application without namespaces to create its first one in the current cluster', async () => {
    api.namespaces.mockResolvedValue({ items: [] });
    const { host } = await mountConfigCenter('/config-center/config?appId=101');

    await click(buttonByText('config-center.config.createFirstNamespace', host));

    expect(document.querySelector('.ant-modal-title')?.textContent).toBe(
      'config-center.config.createNamespace',
    );
    expect(document.querySelector<HTMLInputElement>('.ant-modal input[disabled]')?.value).toBe(
      'billing / DEV / default',
    );
  });

  it('explains shared namespaces when linking one into the current cluster', async () => {
    const { host } = await mountConfigCenter('/config-center/config?appId=101');

    await click(
      host.querySelector<HTMLElement>('[title="config-center.config.linkSharedNamespaceTip"]')!,
    );

    expect(api.publicNamespaces).toHaveBeenCalledWith('301');
    expect(document.querySelector('.ant-modal')?.textContent).toContain(
      'config-center.config.sharedNamespaceDescription',
    );
  });

  it('returns to the application catalog and leaves the workspace route', async () => {
    const { host, router } = await mountConfigCenter('/config-center/config?appId=101');

    await click(
      host.querySelector<HTMLElement>('[title="config-center.config.backToApplications"]')!,
    );

    expect(router.currentRoute.value.query).toEqual({});
    expect(host.querySelector('.app-workspace')).toBeNull();
    expect(host.querySelector('h1')?.textContent).toBe('config-center.config.applications');
  });
});
