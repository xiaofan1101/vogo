import { createApp, h, nextTick } from 'vue';
import { createMemoryHistory } from 'vue-router';

import { afterEach, describe, expect, it } from 'vitest';

import { createPortalRouter } from '../router';
import SiteLink from './SiteLink.vue';

const cleanup: (() => void)[] = [];

async function renderLink(to: string) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(SiteLink, { to }, () => 'link') });
  app.use(createPortalRouter(createMemoryHistory()));
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await nextTick();
  return host;
}

afterEach(() => cleanup.splice(0).forEach((dispose) => dispose()));

describe('siteLink', () => {
  it.each(['javascript:alert(1)', ' JavaScript:alert(1)', 'data:text/html,x', '//evil.example'])(
    'never renders an unsafe href for %s',
    async (to) => {
      const host = await renderLink(to);
      expect(host.querySelector('a')).toBeNull();
      expect(host.textContent).toBe('link');
    },
  );

  it('opens external https links in a new tab', async () => {
    const host = await renderLink('https://example.com');
    const link = host.querySelector('a')!;
    expect(link.getAttribute('href')).toBe('https://example.com');
    expect(link.target).toBe('_blank');
    expect(link.rel).toBe('noopener noreferrer');
  });

  it('routes site paths and keeps the admin entry as a plain link', async () => {
    const newsHost = await renderLink('/news');
    expect(newsHost.querySelector('a')!.getAttribute('href')).toBe('/news');
    const adminHost = await renderLink('/admin/');
    const admin = adminHost.querySelector('a')!;
    expect(admin.getAttribute('href')).toBe('/admin/');
    expect(admin.target).toBe('');
  });
});

describe('siteLink new tab flag', () => {
  it('opens a site path in a new tab when marked external', async () => {
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp({
      render: () => h(SiteLink, { external: true, to: '/promo' }, () => 'link'),
    });
    app.use(createPortalRouter(createMemoryHistory()));
    app.mount(host);
    await nextTick();
    const link = host.querySelector('a')!;
    expect(link.getAttribute('href')).toBe('/promo');
    expect(link.target).toBe('_blank');
    app.unmount();
    host.remove();
  });
});
