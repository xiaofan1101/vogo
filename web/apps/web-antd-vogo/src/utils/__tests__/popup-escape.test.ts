import { createApp, h, nextTick, ref } from 'vue';

import { DatePicker, Modal, Select } from 'ant-design-vue';
import { afterEach, describe, expect, it } from 'vitest';

import { installPopupEscapeGuard } from '../popup-escape';

installPopupEscapeGuard();

let unmount: (() => void) | undefined;

afterEach(() => {
  unmount?.();
  unmount = undefined;
  document.body.replaceChildren();
});

async function settle() {
  await nextTick();
  await new Promise((resolve) => setTimeout(resolve, 50));
}

function escape(target: Element) {
  target.dispatchEvent(
    new KeyboardEvent('keydown', { bubbles: true, key: 'Escape', keyCode: 27, which: 27 }),
  );
}

async function mountDialog(control: () => ReturnType<typeof h>) {
  const open = ref(true);
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({
    setup: () => () =>
      h(
        Modal,
        { open: open.value, 'onUpdate:open': (value: boolean) => (open.value = value) },
        { default: control },
      ),
  });
  app.mount(host);
  unmount = () => app.unmount();
  await settle();
  return open;
}

describe('popup escape guard', () => {
  it('closes only the dropdown, keeping the form behind it', async () => {
    const open = await mountDialog(() =>
      h(Select, { options: [{ label: 'One', value: 1 }], showSearch: true }),
    );
    const expanded = () => document.querySelector('.ant-select-open') !== null;
    document
      .querySelector('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await settle();
    expect(expanded()).toBe(true);

    const input = document.querySelector('.ant-select input')!;
    escape(input);
    await settle();
    expect(expanded()).toBe(false);
    expect(open.value).toBe(true);

    // 下拉已经收起，再按一次才关闭弹窗。
    escape(input);
    await settle();
    expect(open.value).toBe(false);
  });

  it('closes only the date panel', async () => {
    const panel = ref(true);
    const open = await mountDialog(() =>
      h(DatePicker, { onOpenChange: (value: boolean) => (panel.value = value), open: panel.value }),
    );
    escape(document.querySelector('.ant-picker input')!);
    await settle();
    expect(panel.value).toBe(false);
    expect(open.value).toBe(true);
  });
});
