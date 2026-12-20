import { createApp } from 'vue';

import Antd from 'ant-design-vue';
import { expect, it, vi } from 'vitest';

import { resizableColumnsDirective } from '#/components/resizable-table/native-column-resize';

import { registerAntdComponents } from '../antd-components';

it('installs the project controls without warnings and preserves the other Ant Design registrations', () => {
  // 从原生安装过程收集名称，升级 antd 后新增的表单、表格子组件也要保留。
  const root = () => null;
  const native = createApp(root);
  const register = vi.spyOn(native, 'component');
  native.use(Antd);
  const names = register.mock.calls.map(([name]) => name);
  register.mockRestore();

  const app = createApp(root);
  const warn = vi.spyOn(console, 'warn');
  try {
    registerAntdComponents(app);
    expect(warn).not.toHaveBeenCalled();
  } finally {
    warn.mockRestore();
  }

  for (const name of names) expect(app.component(name), name).toBeDefined();
  const wrapped = names.filter((name) => app.component(name) !== native.component(name));
  expect(wrapped.toSorted()).toEqual(['AFormItem', 'ATable']);
  expect(app.directive('resizable-columns')).toBe(resizableColumnsDirective);
  expect(app.config.globalProperties).toMatchObject(native.config.globalProperties);
});
