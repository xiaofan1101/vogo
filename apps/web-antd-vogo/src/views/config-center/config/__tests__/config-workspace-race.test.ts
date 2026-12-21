import { createApp, defineComponent, h, nextTick } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';

import { describe, expect, it, vi } from 'vitest';

import { useConfigWorkspace } from '../use-config-workspace';

const api = vi.hoisted(() => ({
  apps: vi.fn(),
  clusters: vi.fn(),
  environments: vi.fn(),
  items: vi.fn(),
  links: vi.fn(),
  namespaces: vi.fn(),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/config-center', () => ({
  getConfigAppsApi: api.apps,
  getConfigClustersApi: api.clusters,
  getConfigEnvironmentsApi: api.environments,
  getConfigItemsApi: api.items,
  getConfigNamespacesApi: api.namespaces,
  getNamespaceLinksApi: api.links,
}));

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

describe('config workspace switching', () => {
  it('ignores the clusters of an environment the user already left', async () => {
    api.apps.mockResolvedValue({ items: [], total: 0 });
    api.environments.mockResolvedValue({ items: [] });
    api.namespaces.mockResolvedValue({ items: [] });
    api.links.mockResolvedValue({ items: [] });
    api.items.mockResolvedValue({ items: [], total: 0 });
    let resolveProd: (value: unknown) => void = () => {};
    api.clusters.mockImplementation((environmentId: string) =>
      environmentId === 'prod'
        ? new Promise((resolve) => (resolveProd = resolve))
        : Promise.resolve({ items: [{ code: 'default', id: 'dev-cluster' }] }),
    );
    let workspace!: ReturnType<typeof useConfigWorkspace>;
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ component: { render: () => null }, path: '/' }],
    });
    const app = createApp(
      defineComponent({
        setup() {
          workspace = useConfigWorkspace(() => {});
          return () => h('div');
        },
      }),
    );
    app.use(router);
    app.mount(document.createElement('div'));
    await flush();

    const leaving = workspace.handleEnvironmentChange('prod');
    await workspace.handleEnvironmentChange('dev');
    resolveProd({ items: [{ code: 'default', id: 'prod-cluster' }] });
    await leaving;
    await flush();

    expect(workspace.selectedEnvironmentId.value).toBe('dev');
    expect(workspace.selectedClusterId.value).toBe('dev-cluster');
    expect(workspace.clusters.value.map((item) => item.id)).toEqual(['dev-cluster']);
    app.unmount();
  });
});
