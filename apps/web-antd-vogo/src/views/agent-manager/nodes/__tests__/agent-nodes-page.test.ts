import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import NodesPage from '../index.vue';

const api = vi.hoisted(() => ({ connections: vi.fn(), environments: vi.fn(), nodes: vi.fn() }));
vi.mock('#/api/agent-manager', () => ({
  approveAgentNodeApi: vi.fn(),
  deleteAgentNodeApi: vi.fn(),
  drainAgentNodeApi: vi.fn(),
  getAgentConnectionsApi: api.connections,
  getAgentNodesApi: api.nodes,
  getRuntimeEnvironmentOptionsApi: api.environments,
  setAgentNodeStatusApi: vi.fn(),
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.default?.()]);
    },
  },
}));

const cleanup: (() => void)[] = [];
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(NodesPage) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function rowCells() {
  const headers = [...document.querySelectorAll('.ant-table-thead th')].map(
    (cell) => cell.textContent?.trim() ?? '',
  );
  const cells = [...document.querySelectorAll('.ant-table-tbody tr.ant-table-row')[0]!.children];
  return Object.fromEntries(headers.map((title, index) => [title, cells[index]?.textContent]));
}

describe('Agent nodes page', () => {
  it('shows the configuration revision each Agent last acknowledged', async () => {
    api.environments.mockResolvedValue({ items: [] });
    api.connections.mockResolvedValue({ items: [] });
    api.nodes.mockResolvedValue({
      items: [
        {
          agentId: 'agent-1',
          agentType: 'task',
          capabilities: [],
          configRevision: '7',
          environmentCode: 'production',
          environmentId: 'env-1',
          environmentName: 'Production',
          id: 'node-1',
          labels: {},
          machineId: 'machine-1',
          name: 'Agent 1',
          status: 'online',
        },
      ],
      total: 1,
    });

    await mountPage();

    expect(rowCells()['agent-manager.configuration.revision']?.trim()).toBe('7');
  });
});
