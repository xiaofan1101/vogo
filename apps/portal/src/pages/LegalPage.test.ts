import { createApp, h, nextTick, ref } from 'vue';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { copy } from '../copy';

const getLegalDocumentApi = vi.hoisted(() => vi.fn());
vi.mock('../api', () => ({ getLegalDocumentApi }));

const DOCUMENTS = {
  privacy: {
    content: '## 一、我们收集哪些信息\n客服邮箱：help@nova.example.com',
    kind: 'privacy',
    title: '隐私政策',
    version: '2026-12-01T00:00:00Z',
  },
  terms: {
    content: [
      '## 一、适用范围',
      '<script>alert(1)</script><img src=x onerror="alert(2)">',
      '[点我](javascript:alert(3)) [站内](/member) [外站](//evil.example.com)',
    ].join('\n\n'),
    kind: 'terms',
    title: '用户协议',
    version: '2026-12-03T08:04:05Z',
  },
};

afterEach(() => {
  document.body.replaceChildren();
  getLegalDocumentApi.mockReset();
});

async function mountLegal(kind: 'privacy' | 'terms') {
  getLegalDocumentApi.mockImplementation(async (value: 'privacy' | 'terms') => DOCUMENTS[value]);
  const { default: LegalPage } = await import('./LegalPage.vue');
  const current = ref(kind);
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(LegalPage, { kind: current.value }) });
  app.mount(host);
  await vi.waitFor(() => expect(host.querySelector('h1')).not.toBeNull());
  return { app, current, host };
}

describe('legal page', () => {
  it('renders the agreement as escaped Markdown without running tenant HTML', async () => {
    const { host } = await mountLegal('terms');

    expect(getLegalDocumentApi).toHaveBeenCalledWith('terms');
    expect(host.querySelector('h1')?.textContent).toBe('用户协议');
    expect(host.querySelector('.markdown-body h2')?.textContent).toBe('一、适用范围');
    expect(host.querySelector('script, img')).toBeNull();
    expect(host.textContent).toContain('<script>alert(1)</script>');
    const hrefs = [...host.querySelectorAll('a')].map((link) => link.getAttribute('href'));
    expect(hrefs).toEqual(['/member']);
    expect(host.innerHTML).not.toContain('javascript:');
    // 测试里没有加载站点，标题只有页面名。
    expect(document.title).toBe('用户协议');
  });

  it('switches to the other document when the route changes', async () => {
    const { current, host } = await mountLegal('terms');

    current.value = 'privacy';
    await vi.waitFor(() => expect(host.querySelector('h1')?.textContent).toBe('隐私政策'));
    expect(host.textContent).toContain('help@nova.example.com');
    expect(document.title).toBe('隐私政策');
  });

  it('says so when the agreement cannot be loaded', async () => {
    getLegalDocumentApi.mockRejectedValue(new Error('network'));
    const { default: LegalPage } = await import('./LegalPage.vue');
    const host = document.createElement('div');
    document.body.append(host);
    createApp({ render: () => h(LegalPage, { kind: 'privacy' }) }).mount(host);
    await nextTick();
    await vi.waitFor(() => expect(host.textContent).toContain(copy.legalUnavailable));
  });
});
