import type { Component } from 'vue';

import { createMemoryHistory, createRouter } from 'vue-router';

import { describe, expect, it, vi } from 'vitest';

import routes from '../routes/modules/agent-manager';

vi.mock('#/api/request', () => ({ requestClient: {} }));

/** 要按需加载四个 Agent 页面，单独跑约 2.5 秒；机器忙时会超过默认的 5 秒。 */
const PAGE_IMPORT_TIMEOUT_MS = 30_000;

describe('agent Manager routes', { timeout: PAGE_IMPORT_TIMEOUT_MS }, () => {
  it('opens the four Agent pages under /agent-manager, starting with runtime environments', async () => {
    const router = createRouter({ history: createMemoryHistory(), routes });

    await router.push('/agent-manager');
    expect(router.currentRoute.value.fullPath).toBe('/agent-manager/environments');

    const pages: Record<string, string | undefined> = {};
    const routeNames: Record<string, string | undefined> = {};
    for (const page of ['environments', 'nodes', 'configuration', 'diagnostics']) {
      await router.push(`/agent-manager/${page}`);
      const matched = router.currentRoute.value.matched;
      expect(matched.map((record) => record.path)).toEqual([
        '/agent-manager',
        `/agent-manager/${page}`,
      ]);
      const component = matched.at(-1)?.components?.default as Component & { name?: string };
      pages[page] = component?.name;
      routeNames[page] = router.currentRoute.value.name?.toString();
    }

    expect(pages).toEqual({
      configuration: 'AgentConfiguration',
      diagnostics: 'AgentDiagnostics',
      environments: 'AgentRuntimeEnvironments',
      nodes: 'AgentNodes',
    });
    // 路由名与页面组件名、后端菜单名一致。
    expect(routeNames).toEqual(pages);
  });
});
