import { createMemoryHistory, createRouter } from 'vue-router';

import { describe, expect, it } from 'vitest';

import { generateRoutesByBackend } from '../generate-routes-backend';

describe('generateRoutesByBackend', () => {
  it('should resolve backend component paths with app alias prefix', async () => {
    const component = () => Promise.resolve({ default: {} });

    const routes = await generateRoutesByBackend({
      fetchMenuListAsync: async () => [
        {
          component: '#/views/system/user/index.vue',
          meta: { title: '用户管理' },
          name: 'UserManagement',
          path: '/system/user',
        },
      ],
      pageMap: {
        '../views/system/user/index.vue': component,
      },
      router: createRouter({ history: createMemoryHistory(), routes: [] }),
      routes: [],
    });

    expect(routes[0]?.component).toBe(component);
  });
});
