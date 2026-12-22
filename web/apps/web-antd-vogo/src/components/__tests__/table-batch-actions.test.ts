/* eslint-disable vue/one-component-per-file -- Isolated Ant Design stubs. */
import { createApp, defineComponent, h, nextTick, reactive, ref } from 'vue';

import { afterEach, describe, expect, it, vi } from 'vitest';

import TableBatchActions from '../table-batch-actions.vue';

const granted = ref<string[]>([]);
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => granted.value.includes(code)),
  }),
}));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
}));

type LoadingAction = '' | 'delete' | 'disable' | 'enable';

interface ActionState {
  deleteDisabled: boolean;
  disableDisabled: boolean;
  enableDisabled: boolean;
  loadingAction: LoadingAction;
  selectedCount: number;
}

interface StaticProps {
  actions?: { key: string; label: string; run: () => Promise<void> }[];
  allowDelete?: boolean;
  allowDisable?: boolean;
  allowEnable?: boolean;
  allowStatus?: boolean;
  deleteAccessCode?: string;
  statusAccessCode?: string;
}

const DEFAULT_STATIC_PROPS: StaticProps = { allowDelete: true, deleteAccessCode: 'user:delete' };

const cleanups: (() => void)[] = [];
function mountActions(staticProps: StaticProps = DEFAULT_STATIC_PROPS) {
  const element = document.createElement('div');
  document.body.append(element);
  const props = reactive<ActionState>({
    selectedCount: 0,
    deleteDisabled: false,
    disableDisabled: false,
    enableDisabled: false,
    loadingAction: '',
  });
  const remove = vi.fn();
  const enable = vi.fn();
  const disable = vi.fn();
  const app = createApp({
    render: () =>
      h(TableBatchActions, {
        ...props,
        ...staticProps,
        onDelete: remove,
        onDisable: disable,
        onEnable: enable,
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
  const buttonOf = (label: string) =>
    [...element.querySelectorAll('button')].find((item) => item.textContent?.trim() === label);
  // 点确认框本身而不是按钮：按钮禁用时浏览器不派发点击，这里要验证确认框也拦住。
  const confirm = (label: string) =>
    buttonOf(label)!.closest<HTMLElement>('.confirmation')!.click();
  return {
    button: () => buttonOf('operations.common.batchDelete'),
    buttonOf,
    confirm,
    disable,
    element,
    enable,
    props,
    remove,
  };
}
afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  granted.value = [];
});

describe('persistent batch actions', () => {
  it('仅运行中的自定义操作显示加载状态，失败后保留勾选并允许重试', async () => {
    let reject!: (e: Error) => void;
    const retry = vi.fn(
      () =>
        new Promise<void>((_, fail) => {
          reject = fail;
        }),
    );
    const cancel = vi.fn(async () => {});
    const view = mountActions({
      actions: [
        { key: 'retry', label: '重试', run: retry },
        { key: 'cancel', label: '取消', run: cancel },
      ],
    });
    view.props.selectedCount = 2;
    await nextTick();
    view.confirm('重试');
    await nextTick();
    expect(view.buttonOf('重试')!.getAttribute('loading')).toBe('true');
    expect(view.buttonOf('取消')!.disabled).toBe(true);
    view.confirm('取消');
    expect(cancel).not.toHaveBeenCalled();
    reject(new Error('failed'));
    await vi.waitFor(() => expect(view.buttonOf('重试')!.disabled).toBe(false));
    expect(view.remove).not.toHaveBeenCalled();
    view.confirm('取消');
    expect(cancel).toHaveBeenCalledOnce();
  });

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

  it('shows how many rows are selected', async () => {
    granted.value = ['user:delete'];
    const view = mountActions();
    expect(view.element.textContent).toContain('operations.common.selectedCount:{"count":0}');
    view.props.selectedCount = 3;
    await nextTick();
    expect(view.element.textContent).toContain('operations.common.selectedCount:{"count":3}');
  });

  it('confirms batch enable and disable only for a selection the account may change', async () => {
    granted.value = ['user:edit'];
    const view = mountActions({ allowStatus: true, statusAccessCode: 'user:edit' });
    const enableButton = () => view.buttonOf('operations.common.batchEnable');
    const disableButton = () => view.buttonOf('operations.common.batchDisable');
    expect(enableButton()!.disabled).toBe(true);
    expect(disableButton()!.disabled).toBe(true);
    view.confirm('operations.common.batchEnable');
    view.confirm('operations.common.batchDisable');
    expect(view.enable).not.toHaveBeenCalled();
    expect(view.disable).not.toHaveBeenCalled();

    view.props.selectedCount = 2;
    await nextTick();
    view.confirm('operations.common.batchEnable');
    view.confirm('operations.common.batchDisable');
    expect(view.enable).toHaveBeenCalledOnce();
    expect(view.disable).toHaveBeenCalledOnce();

    // 选中的行里有不能启用的：启用按钮禁用，停用不受影响。
    view.props.enableDisabled = true;
    await nextTick();
    expect(enableButton()!.disabled).toBe(true);
    expect(disableButton()!.disabled).toBe(false);
    view.confirm('operations.common.batchEnable');
    expect(view.enable).toHaveBeenCalledOnce();

    // 一个批量操作进行中时，其他批量操作都不能再确认。
    view.props.enableDisabled = false;
    view.props.loadingAction = 'enable';
    await nextTick();
    expect(enableButton()!.disabled).toBe(true);
    expect(disableButton()!.disabled).toBe(true);
    view.confirm('operations.common.batchDisable');
    expect(view.disable).toHaveBeenCalledOnce();

    granted.value = [];
    await nextTick();
    expect(enableButton()).toBeUndefined();
    expect(disableButton()).toBeUndefined();
  });

  it('offers only the status direction the page allows', () => {
    granted.value = ['user:edit'];
    const view = mountActions({ allowEnable: true, statusAccessCode: 'user:edit' });
    expect(view.buttonOf('operations.common.batchEnable')).toBeDefined();
    expect(view.buttonOf('operations.common.batchDisable')).toBeUndefined();
    expect(view.buttonOf('operations.common.batchDelete')).toBeUndefined();
  });
});
