import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import DictSelect from '../dict-select.vue';
import DictTag from '../dict-tag.vue';

const api = vi.hoisted(() => ({ options: vi.fn() }));
vi.mock('#/api/system/dict-data', () => ({ getDictOptionsApi: api.options }));
vi.mock('#/locales', () => ({
  $t: (key: string) => ({ 'dict.userGender.male': '男' })[key] ?? key,
  $te: (key: string) => key === 'dict.userGender.male',
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

function mount(render: () => ReturnType<typeof h>) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  vi.clearAllMocks();
});

describe('dictionary components', () => {
  it('shows the translated label and color of a value', async () => {
    api.options.mockResolvedValue({
      items: {
        tag_gender: [
          {
            cssClass: '',
            isDefault: true,
            label: 'dict.userGender.male',
            listClass: 'blue',
            value: '1',
          },
        ],
      },
    });
    mount(() => h(DictTag, { type: 'tag_gender', value: 1 }));
    await flush();
    const tag = document.querySelector('.ant-tag');
    expect(tag?.textContent).toBe('男');
    expect(tag?.className).toContain('ant-tag-blue');
  });

  it('falls back to the raw value when the dictionary has no such item', async () => {
    api.options.mockResolvedValue({ items: { tag_missing: [] } });
    mount(() => h(DictTag, { type: 'tag_missing', value: '7' }));
    await flush();
    expect(document.body.textContent).toContain('7');
  });

  it('keeps numeric field values numeric when selecting', async () => {
    api.options.mockResolvedValue({
      items: {
        select_gender: [
          {
            cssClass: '',
            isDefault: false,
            label: 'dict.userGender.male',
            listClass: '',
            value: '1',
          },
        ],
      },
    });
    const value = ref<number | undefined>();
    mount(() =>
      h(DictSelect, {
        'onUpdate:value': (next?: number | string) => (value.value = next as number | undefined),
        type: 'select_gender',
        value: value.value,
        valueType: 'number',
      }),
    );
    await flush();
    document
      .querySelector<HTMLElement>('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    document.querySelector<HTMLElement>('.ant-select-item-option')!.click();
    await flush();
    expect(value.value).toBe(1);
  });
});
