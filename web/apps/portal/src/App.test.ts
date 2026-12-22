import { createApp, defineComponent, h, nextTick, onMounted, reactive } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';

import { describe, expect, it, vi } from 'vitest';

const mocked = vi.hoisted(() => ({
  resolveLoad: () => {},
  state: undefined as unknown as Record<string, unknown>,
}));

vi.mock('./site/use-site', () => ({
  useSite: () => ({
    load: () =>
      new Promise<void>((resolve) => {
        mocked.resolveLoad = resolve;
      }),
    siteName: () => 'Nova',
    state: mocked.state,
  }),
}));
vi.mock('./member/use-member', () => ({
  useMember: () => ({ load: async () => {}, state: { menus: [] } }),
}));

describe('portal shell', () => {
  it('mounts the page once even when the site template changes after loading', async () => {
    mocked.state = reactive({
      articles: [],
      brandColor: '#1d4ed8',
      error: '',
      hasDocs: false,
      loaded: false,
      loading: true,
      sections: {},
      template: 'clean',
    });
    let mounts = 0;
    const Page = defineComponent({
      setup() {
        onMounted(() => {
          mounts += 1;
        });
        return () => h('p', 'member page');
      },
    });
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ component: Page, path: '/auth/member/callback' }],
    });
    await router.push('/auth/member/callback?flow=1&ticket=t');
    const { default: App } = await import('./App.vue');
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp(App);
    app.use(router);
    app.mount(host);
    await nextTick();

    Object.assign(mocked.state, { loaded: true, loading: false, template: 'midnight' });
    mocked.resolveLoad();
    await nextTick();
    await nextTick();

    expect(host.textContent).toContain('member page');
    expect(mounts).toBe(1);
    app.unmount();
    host.remove();
  });
});
