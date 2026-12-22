import { createApp, h, nextTick } from 'vue';

import { expect, it, vi } from 'vitest';

it('updates the tabs overflow menu after resize delivery on both shrink and grow', async () => {
  vi.useFakeTimers({ toFake: ['requestAnimationFrame', 'cancelAnimationFrame'] });
  const observers = new Map<Element, () => void>();
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(private callback: ResizeObserverCallback) {}
      disconnect() {}
      observe(target: Element) {
        observers.set(target, () => this.callback([{ target } as ResizeObserverEntry], this));
      }
      unobserve() {}
    },
  );
  // Ant Design Vue 在模块加载时选取 ResizeObserver。
  const { TabPane, Tabs } = await import('ant-design-vue');
  const app = createApp(() =>
    h(Tabs, null, () => ['订单', '流水', '退款'].map((tab) => h(TabPane, { key: tab, tab }))),
  );
  const host = document.createElement('div');
  document.body.append(host);
  try {
    app.mount(host);
    await nextTick();
    const wrap = host.querySelector('.ant-tabs-nav-wrap')!;
    const list = host.querySelector('.ant-tabs-nav-list')!;
    let width = 360;
    Object.defineProperty(wrap, 'offsetWidth', { get: () => width });
    Object.defineProperty(list, 'offsetWidth', { value: 300 });
    host.querySelectorAll('.ant-tabs-tab').forEach((tab, index) => {
      Object.defineProperties(tab, {
        offsetLeft: { value: index * 100 },
        offsetWidth: { value: 100 },
      });
    });
    const resize = async () => {
      observers.get(wrap)!();
      observers.get(list)!();
      await Promise.resolve();
      await nextTick();
    };
    const nextFrame = async () => {
      vi.advanceTimersToNextFrame();
      await nextTick();
    };
    const more = () => host.querySelector('.ant-tabs-nav-more');
    await resize();
    await nextFrame();
    await nextFrame();
    expect(more()).toBeNull();

    width = 150;
    await resize();
    expect(more()).toBeNull();
    await nextFrame();
    expect(more()).not.toBeNull();

    width = 360;
    await resize();
    expect(more()).not.toBeNull();
    await nextFrame();
    expect(more()).toBeNull();
  } finally {
    app.unmount();
    host.remove();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  }
});
