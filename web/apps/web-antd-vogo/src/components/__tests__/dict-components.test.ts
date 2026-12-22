import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import DictCheckbox from '../dict-checkbox.vue';
import DictRadio from '../dict-radio.vue';
import DictSelect from '../dict-select.vue';
import DictTag from '../dict-tag.vue';

const api = vi.hoisted(() => ({ options: vi.fn() }));
vi.mock('#/api/system/dict-data', () => ({ getDictOptionsApi: api.options }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));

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
  // 字典标签由后端按界面语言翻译好返回，组件原样显示。
  it('shows the label returned by the server and the color of a value', async () => {
    api.options.mockResolvedValue({
      items: {
        tag_gender: [
          {
            cssClass: '',
            isDefault: true,
            label: '男',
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
            label: '男',
            listClass: '',
            value: '1',
          },
        ],
      },
    });
    const value = ref<number | string | string[]>();
    mount(() =>
      h(DictSelect, {
        'onUpdate:value': (next) => (value.value = next),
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

  it('preserves a numeric zero for radios and string arrays for both multi-value controls', async () => {
    api.options.mockResolvedValue({
      items: {
        flags: [
          { label: 'Zero', value: '0' },
          { label: 'One', value: '1' },
        ],
      },
    });
    const radio = ref<number | string | undefined>(1);
    const checks = ref<string[] | undefined>(['1']);
    const selected = ref<number | string | string[] | undefined>(['0']);
    mount(() =>
      h('div', [
        h(DictRadio, {
          'onUpdate:value': (next) => (radio.value = next),
          type: 'flags',
          value: radio.value,
          valueType: 'number',
        }),
        h(DictCheckbox, {
          'onUpdate:value': (next) => (checks.value = next),
          type: 'flags',
          value: checks.value,
        }),
        h(DictSelect, {
          mode: 'multiple',
          'onUpdate:value': (next) => (selected.value = next),
          type: 'flags',
          value: selected.value,
        }),
      ]),
    );
    await flush();
    expect(api.options).toHaveBeenCalledTimes(1);
    expect(document.querySelector('.ant-select-selection-item')?.textContent).toContain('Zero');
    expect(document.querySelector<HTMLInputElement>('input[type=radio]:checked')?.value).toBe('1');
    document.querySelector<HTMLInputElement>('input[type=radio]')!.click();
    document.querySelector<HTMLInputElement>('input[type=checkbox]')!.click();
    document
      .querySelector<HTMLElement>('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    document.querySelectorAll<HTMLElement>('.ant-select-item-option')[1]!.click();
    await flush();
    expect(radio.value).toBe(0);
    expect(checks.value).toEqual(['0', '1']);
    expect(selected.value).toEqual(['0', '1']);
  });
});
