import { createApp, defineComponent, h, nextTick, reactive, ref } from 'vue';

import { afterEach, describe, expect, it, vi } from 'vitest';

const granted = ref<string[]>([]);
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => granted.value.includes(code)),
  }),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));

import TableBatchActions from '../table-batch-actions.vue';

const cleanups: (() => void)[] = [];
function mountActions() {
  const element = document.createElement('div');
  document.body.append(element);
  const props = reactive({
    selectedCount: 0,
    deleteDisabled: false,
    loadingAction: '' as '' | 'delete',
  });
  const remove = vi.fn();
  const app = createApp({
    render: () =>
      h(TableBatchActions, {
        ...props,
        allowDelete: true,
        deleteAccessCode: 'user:delete',
        onDelete: remove,
      }),
  });
  app.component(
    'AButton',
    defineComponent({
      setup(_, { slots }) {
        return () => h('button', slots.default?.());
      },
    }),
  );
  app.component(
    'ASpace',
    defineComponent({
      setup(_, { slots }) {
        return () => h('div', slots.default?.());
      },
    }),
  );
  app.component(
    'APopconfirm',
    defineComponent({
      props: { disabled: Boolean },
      emits: ['confirm'],
      setup(props, { slots, emit }) {
        return () =>
          h(
            'div',
            {
              class: 'confirmation',
              onClick: () => {
                if (!props.disabled) emit('confirm');
              },
            },
            slots.default?.(),
          );
      },
    }),
  );
  app.mount(element);
  cleanups.push(() => {
    app.unmount();
    element.remove();
  });
  const button = () =>
    [...element.querySelectorAll('button')].find(
      (item) => item.textContent?.trim() === 'operations.common.batchDelete',
    );
  return { element, props, remove, button };
}
afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  granted.value = [];
});

describe('persistent batch actions', () => {
  it('keeps authorized actions visible but cannot confirm with an empty selection', async () => {
    granted.value = ['user:delete'];
    const view = mountActions();
    expect(view.button()).toBeDefined();
    expect(view.button()!.disabled).toBe(true);
    view.element.querySelector<HTMLElement>('.confirmation')!.click();
    expect(view.remove).not.toHaveBeenCalled();
    view.props.selectedCount = 2;
    await nextTick();
    expect(view.button()!.disabled).toBe(false);
    view.button()!.click();
    expect(view.remove).toHaveBeenCalledOnce();
    view.props.selectedCount = 0;
    await nextTick();
    expect(view.button()!.disabled).toBe(true);
  });

  it('disables ineligible selections and hides actions when permission is revoked', async () => {
    granted.value = ['user:delete'];
    const view = mountActions();
    view.props.selectedCount = 1;
    view.props.deleteDisabled = true;
    await nextTick();
    expect(view.button()).toBeDefined();
    expect(view.button()!.disabled).toBe(true);
    granted.value = [];
    await nextTick();
    expect(view.button()).toBeUndefined();
    expect(view.remove).not.toHaveBeenCalled();
  });
});
