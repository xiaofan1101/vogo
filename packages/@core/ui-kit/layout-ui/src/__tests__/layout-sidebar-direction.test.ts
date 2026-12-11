import type { App } from 'vue';

import { computed, createApp, defineComponent, h, nextTick } from 'vue';

import { afterEach, describe, expect, it, vi } from 'vitest';

import LayoutSidebar from '../components/layout-sidebar.vue';

vi.mock('@vben-core/composables', async (importOriginal) => {
  const actual =
    await importOriginal<typeof import('@vben-core/composables')>();
  return {
    ...actual,
    useScrollLock: () => computed({ get: () => false, set: () => {} }),
  };
});

let activeApp: App | undefined;

function mountSidebar(props: Record<string, unknown>) {
  const Consumer = defineComponent(
    () => () =>
      h(LayoutSidebar, {
        collapse: false,
        expandOnHover: true,
        expandOnHovering: false,
        extraCollapse: false,
        extraVisible: true,
        extraWidth: 224,
        fixedExtra: true,
        headerHeight: 50,
        mixedWidth: 80,
        theme: 'dark',
        themeSub: 'dark',
        width: 224,
        ...props,
      }),
  );
  const host = document.createElement('div');
  document.body.append(host);
  activeApp = createApp(Consumer);
  activeApp.mount(host);
}

function aside(): HTMLElement {
  const element = document.querySelector<HTMLElement>('aside');
  if (!element) throw new TypeError('sidebar not rendered');
  return element;
}

afterEach(() => {
  activeApp?.unmount();
  activeApp = undefined;
  document.body.innerHTML = '';
  document.documentElement.dir = '';
});

/** 阿拉伯语等从右往左的界面：侧边栏贴页面右边，隐藏时向右移出，多出的宽度从左边裁掉。 */
describe('layout-sidebar in right-to-left pages', () => {
  it('sticks to the start edge instead of the physical left edge', () => {
    mountSidebar({ isSidebarMixed: false, show: true });

    expect(aside().classList.contains('start-0')).toBe(true);
    expect(aside().classList.contains('left-0')).toBe(false);
  });

  it('slides out toward the start edge when hidden', async () => {
    document.documentElement.dir = 'rtl';
    mountSidebar({ isSidebarMixed: false, show: false });
    await nextTick();

    expect(aside().style.transform).toBe('translate3d(100%, 0, 0)');
  });

  it('slides out to the left when hidden in left-to-right pages', () => {
    mountSidebar({ isSidebarMixed: false, show: false });

    expect(aside().style.transform).toBe('translate3d(-100%, 0, 0)');
  });

  it('clips the extra width from the end side in right-to-left pages', async () => {
    document.documentElement.dir = 'rtl';
    mountSidebar({
      collapse: true,
      collapseWidth: 60,
      isSidebarMixed: false,
      show: true,
    });
    await nextTick();

    expect(aside().style.clipPath).toMatch(
      /^inset\(0(px)? 0(px)? 0(px)? \d+px\)$/,
    );
  });

  it('places the second-level panel after the first column along the reading direction', () => {
    mountSidebar({ isSidebarMixed: true, show: true, width: 80 });
    const panel = [
      ...document.querySelectorAll<HTMLElement>('aside > div'),
    ].find((el) => el.classList.contains('fixed'));

    expect(panel?.style.insetInlineStart).toBe('80px');
    expect(panel?.style.left).toBe('');
  });
});
