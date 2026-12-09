import type { Component } from 'vue';

import { createMemoryHistory, createRouter } from 'vue-router';

import { describe, expect, it, vi } from 'vitest';

import routes from '../routes/modules/agent-manager';

vi.mock('#/api/request', () => ({ requestClient: {} }));

describe('Agent Manager routes', () => {
  it('opens the four Agent pages under /agent-manager, starting with runtime environments', async () => {
    const router = createRouter({ history: createMemoryHistory(), routes });

    await router.push('/agent-manager');
    expect(router.currentRoute.value.fullPath).toBe('/agent-manager/environments');

    const pages: Record<string, string | undefined> = {};
    for (const page of ['environments', 'nodes', 'configuration', 'diagnostics']) {
      await router.push(`/agent-manager/${page}`);
      const matched = router.currentRoute.value.matched;
      expect(matched.map((record) => record.path)).toEqual([
        '/agent-manager',
        `/agent-manager/${page}`,
      ]);
      const component = matched.at(-1)?.components?.default as Component & { name?: string };
      pages[page] = component?.name;
    }

    expect(pages).toEqual({
      configuration: 'AgentConfiguration',
      diagnostics: 'AgentDiagnostics',
      environments: 'AgentRuntimeEnvironments',
      nodes: 'AgentNodes',
    });
  });
});
