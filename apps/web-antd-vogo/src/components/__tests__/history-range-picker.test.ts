/* eslint-disable vue/one-component-per-file -- Isolated Ant Design event stubs. */
import { createApp, h, nextTick, ref } from 'vue';

import { afterEach, describe, expect, it, vi } from 'vitest';

import HistoryRangePicker from '../history-range-picker.vue';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('ant-design-vue', async () => {
  const { defineComponent, h } = await import('vue');
  const { default: dayjs } = await import('dayjs');
  return {
    Button: defineComponent({
      setup:
        (_, { slots }) =>
        () =>
          h('button', slots.default?.()),
    }),
    DatePicker: {
      RangePicker: defineComponent({
        props: {
          open: Boolean,
          placeholder: { type: Array, default: () => [] },
          showTime: { type: [Boolean, Object], default: false },
        },
        emits: ['openChange', 'calendarChange', 'change'],
        setup:
          (props, { emit, slots }) =>
          () =>
            h('div', { 'data-placeholder': props.placeholder.join('|') }, [
              h('button', { onClick: () => emit('openChange', true) }, 'open range'),
              props.open &&
                h('div', [
                  h(
                    'button',
                    {
                      onClick: () =>
                        emit('calendarChange', [
                          dayjs('2026-09-01 10:15:32'),
                          dayjs('2026-09-02 14:30:47'),
                        ]),
                    },
                    'time range',
                  ),
                  slots.renderExtraFooter?.(),
                  props.showTime &&
                    h(
                      'button',
                      {
                        onClick: () =>
                          emit('change', [
                            dayjs('2026-09-01 10:15:32'),
                            dayjs('2026-09-02 14:30:47'),
                          ]),
                      },
                      'native confirm',
                    ),
                ]),
            ]),
      }),
    },
  };
});

const cleanups: (() => void)[] = [];
afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  vi.useRealTimers();
});

function mountPicker(props: { showTime?: boolean; valueFormat?: string } = {}) {
  const value = ref<[string, string]>();
  const element = document.createElement('div');
  document.body.append(element);
  const app = createApp({
    render: () =>
      h(HistoryRangePicker, {
        ...props,
        value: value.value,
        'onUpdate:value': (range) => {
          value.value = range;
        },
      }),
  });
  app.mount(element);
  cleanups.push(() => {
    app.unmount();
    element.remove();
  });
  const button = (label: string) =>
    [...element.querySelectorAll('button')].find((item) => item.textContent === label)!;
  const click = async (label: string) => {
    button(label).click();
    await nextTick();
  };
  return { value, button, click, element };
}

describe('history range picker', () => {
  it('covers whole days from shortcuts in the date-time mode and clears the pair', async () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(2026, 8, 7, 10));
    const picker = mountPicker();
    await picker.click('open range');
    await picker.click('core.datePicker.today');
    expect(picker.value.value).toEqual(['2026-09-07 00:00:00', '2026-09-07 23:59:59']);
    await picker.click('open range');
    await picker.click('core.datePicker.last7Days');
    expect(picker.value.value).toEqual(['2026-09-01 00:00:00', '2026-09-07 23:59:59']);
    expect(picker.element.textContent).not.toContain('core.datePicker.last7Days');
    await picker.click('open range');
    await picker.click('core.datePicker.clearRange');
    expect(picker.value.value).toBeUndefined();
  });

  it('keeps shortcuts as whole dates in the date-only mode', async () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(2026, 8, 7, 10));
    const picker = mountPicker({ showTime: false, valueFormat: 'YYYY-MM-DD' });
    await picker.click('open range');
    await picker.click('core.datePicker.today');
    expect(picker.value.value).toEqual(['2026-09-07', '2026-09-07']);
    await picker.click('open range');
    await picker.click('core.datePicker.last7Days');
    expect(picker.value.value).toEqual(['2026-09-01', '2026-09-07']);
  });

  it('refreshes relative shortcuts after midnight without remounting the page', async () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(2026, 8, 7, 23, 59));
    const picker = mountPicker();
    await picker.click('open range');
    await picker.click('core.datePicker.today');
    expect(picker.value.value).toEqual(['2026-09-07 00:00:00', '2026-09-07 23:59:59']);
    vi.setSystemTime(new Date(2026, 8, 8, 0, 1));
    await picker.click('open range');
    await picker.click('core.datePicker.today');
    expect(picker.value.value).toEqual(['2026-09-08 00:00:00', '2026-09-08 23:59:59']);
  });

  it.each([
    [{}, 'core.datePicker.startDateTime|core.datePicker.endDateTime'],
    [
      { showTime: false, valueFormat: 'YYYY-MM-DD' },
      'core.datePicker.startDate|core.datePicker.endDate',
    ],
  ])('asks for what the mode accepts in the placeholders (%o)', (props, placeholder) => {
    const picker = mountPicker(props);
    expect(
      picker.element.querySelector<HTMLElement>('[data-placeholder]')?.dataset.placeholder,
    ).toBe(placeholder);
  });

  it('supports hours, minutes and seconds by default and submits on native confirmation', async () => {
    const picker = mountPicker();
    await picker.click('open range');
    await picker.click('time range');
    expect(picker.value.value).toBeUndefined();
    await picker.click('native confirm');
    expect(picker.value.value).toEqual(['2026-09-01 10:15:32', '2026-09-02 14:30:47']);
  });
});
