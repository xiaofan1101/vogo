/* eslint-disable vue/one-component-per-file -- Isolated UI stubs for the filter component. */
import { createApp, defineComponent, h, nextTick, ref } from 'vue';

import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('../history-range-picker.vue', () => ({ default: { render: () => null } }));

import ListMoreFilters from '../list-more-filters.vue';

const cleanups: (() => void)[] = [];
afterEach(() => cleanups.splice(0).forEach((cleanup) => cleanup()));

describe('advanced list filters', () => {
  it('keeps values while locating conditions, submits on Enter and clears all on reset', async () => {
    const values = ref({ phone: '123', status: 0 });
    const search = vi.fn();
    const element = document.createElement('div');
    document.body.append(element);
    const app = createApp({
      render: () =>
        h(ListMoreFilters, {
          modelValue: values.value,
          fields: [
            ...Array.from({ length: 10 }, (_, index) => ({
              key: `extra${index}`,
              label: `Extra ${index}`,
            })),
            { key: 'phone', label: 'Phone' },
            {
              key: 'status',
              label: 'Status',
              kind: 'select',
              options: [{ label: 'Draft', value: 0 }],
            },
          ],
          onSearch: search,
        }),
    });
    app.component(
      'APopover',
      defineComponent({
        setup(_, { slots }) {
          return () => h('div', [slots.default?.(), slots.content?.()]);
        },
      }),
    );
    app.component(
      'AButton',
      defineComponent({
        setup(_, { slots }) {
          return () => h('button', slots.default?.());
        },
      }),
    );
    app.component('ASelect', defineComponent({ render: () => h('select') }));
    app.component(
      'AInput',
      defineComponent({
        props: { value: { type: [String, Number], default: undefined } },
        emits: ['pressEnter', 'update:value'],
        setup(props, { emit }) {
          return () =>
            h('input', {
              value: props.value,
              onInput: (event: Event) =>
                emit('update:value', (event.target as HTMLInputElement).value),
              onKeydown: (event: KeyboardEvent) => {
                if (event.key === 'Enter') emit('pressEnter');
              },
            });
        },
      }),
    );
    app.mount(element);
    cleanups.push(() => {
      app.unmount();
      element.remove();
    });
    const buttons = () => [...element.querySelectorAll('button')];
    expect(buttons()[0]?.textContent).toContain('(2)');
    buttons()[0]!.click();
    expect(values.value).toEqual({ phone: '123', status: 0 });
    const locate = element.querySelector<HTMLInputElement>(
      'input[aria-label="listFilter.findCondition"]',
    )!;
    locate.value = 'phone';
    locate.dispatchEvent(new Event('input'));
    await nextTick();
    expect(element.querySelector('select')).toBeNull();
    expect(values.value).toEqual({ phone: '123', status: 0 });
    const phone = [...element.querySelectorAll('input')].find((input) => input.value === '123')!;
    phone.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
    expect(search).toHaveBeenCalledOnce();
    buttons()
      .find((button) => button.textContent === 'listFilter.clear')!
      .click();
    await nextTick();
    expect(values.value).toEqual({});
    expect(buttons()[0]?.textContent).not.toContain('(');
    expect(search).toHaveBeenCalledTimes(2);
  });
});
