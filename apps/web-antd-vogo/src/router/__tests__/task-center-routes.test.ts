import { createApp, h } from 'vue';
import { createMemoryHistory, createRouter, RouterView } from 'vue-router';

import { afterEach, describe, expect, it, vi } from 'vitest';

import taskCenterRoutes from '../routes/modules/task-center';

function pageMarker(name: string) {
  return { default: { render: () => h('section', { class: 'page' }, name) } };
}
vi.mock('#/views/task-center/overview/index.vue', () => pageMarker('overview page'));
vi.mock('#/views/task-center/jobs/index.vue', () => pageMarker('jobs page'));
vi.mock('#/views/task-center/configuration/index.vue', () => pageMarker('configuration page'));
vi.mock('#/views/task-center/executions/index.vue', () => pageMarker('executions page'));
vi.mock('#/views/task-center/alerts/index.vue', () => pageMarker('alerts page'));

const cleanup: (() => void)[] = [];

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
});

async function mountRouter() {
  const router = createRouter({ history: createMemoryHistory(), routes: taskCenterRoutes });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(RouterView) });
  app.use(router).mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  return { host, router };
}

describe('task center routes', () => {
  it('offers only the overview, jobs, Task Agent configuration, executions, and alerts pages', () => {
    expect(
      taskCenterRoutes.flatMap((route) => route.children ?? []).map((child) => child.path),
    ).toEqual([
      '/task-center/overview',
      '/task-center/jobs',
      '/task-center/configuration',
      '/task-center/executions',
      '/task-center/alerts',
    ]);
  });

  it('opens the overview when entering the task center', async () => {
    const { host, router } = await mountRouter();

    await router.push('/task-center');

    expect(router.currentRoute.value.path).toBe('/task-center/overview');
    expect(host.textContent).toBe('overview page');
  });

  it.each(['overview', 'jobs', 'configuration', 'executions', 'alerts'])(
    'shows the %s page at its menu path',
    async (page) => {
      const { host, router } = await mountRouter();

      await router.push(`/task-center/${page}`);

      expect(host.textContent).toBe(`${page} page`);
    },
  );
});
