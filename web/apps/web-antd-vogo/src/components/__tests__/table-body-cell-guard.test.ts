import type { FunctionalComponent } from 'vue';

import { createApp, h, nextTick, resolveComponent } from 'vue';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { registerResizableTable } from '../resizable-table';

vi.mock('@vben/stores', () => ({ useAccessStore: () => ({ browserSession: '' }) }));
vi.mock('#/api/core/field-access', () => ({ getFieldAccessApi: vi.fn() }));

// Ant Design 的表格换成一个只调用 bodyCell 的替身：一次带列定义，一次不带（线上偶发的情况），
// 没有页面内容时显示「默认」，相当于 Ant Design 的默认单元格内容。
vi.mock('ant-design-vue', async (importOriginal) => {
  const original = await importOriginal<typeof import('ant-design-vue')>();
  // 和 Ant Design 的单元格一样用 customRenderSlot：插槽没有有效内容时用默认内容。
  const { customRenderSlot } = await import('ant-design-vue/es/_util/vnode');
  // 函数式组件：只渲染一行两个单元格。
  const FakeTable: FunctionalComponent = (_props, { slots }) => {
    const cell = (props: Record<string, unknown>) =>
      h(
        'td',
        customRenderSlot(slots, 'bodyCell', props, () => ['默认']),
      );
    return h('table', [
      h('tr', [
        cell({ column: { dataIndex: 'name' }, record: { name: '张三' } }),
        cell({ column: undefined, record: { name: '李四' } }),
      ]),
    ]);
  };
  return { ...original, Table: FakeTable };
});

const cleanups: (() => void)[] = [];

afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
});

describe('cell slots forwarded by <a-table>', () => {
  it('does not hand a body cell without a column to the page template', async () => {
    const errors: unknown[] = [];
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp({
      render: () =>
        h(
          resolveComponent('a-table'),
          { columns: [{ dataIndex: 'name', title: '名称', width: 120 }], pagination: false },
          {
            // 页面模板和真实页面一样直接读 column.dataIndex。
            bodyCell: ({
              column,
              record,
            }: {
              column: { dataIndex: string };
              record: { name: string };
            }) => (column.dataIndex === 'name' ? `页面:${record.name}` : undefined),
          },
        ),
    });
    app.config.errorHandler = (error) => errors.push(error);
    registerResizableTable(app);
    app.mount(host);
    cleanups.push(() => {
      app.unmount();
      host.remove();
    });
    await nextTick();

    expect(errors).toEqual([]);
    expect([...host.querySelectorAll('td')].map((cell) => cell.textContent)).toEqual([
      '页面:张三',
      '默认',
    ]);
  });
});
