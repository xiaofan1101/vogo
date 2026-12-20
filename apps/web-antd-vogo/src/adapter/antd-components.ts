import type { App, Plugin } from 'vue';

import Antd, { Form, Table } from 'ant-design-vue';

import { registerFieldAwareControls } from '#/components/field-aware-controls';
import { registerResizableTable } from '#/components/resizable-table';

export function registerAntdComponents(app: App) {
  // antd 4.2.6 的安装入口逐个调用 use。仅在这里跳过会占用 AFormItem 和 ATable 的两个插件，
  // 其余插件、样式和全局方法仍由 antd 安装，Vue 应用本身的注册方法保持不变。
  Antd.install({
    ...app,
    use(plugin: Plugin) {
      if (plugin !== Form && plugin !== Table) app.use(plugin);
      return this;
    },
  });

  // 保留 Form 和 Table 插件一并注册的其他组件。
  app.component('AForm', Form);
  app.component('AFormItemRest', Form.ItemRest);
  registerFieldAwareControls(app);
  app.component('ATableColumn', Table.Column);
  app.component('ATableColumnGroup', Table.ColumnGroup);
  app.component('ATableSummary', Table.Summary);
  app.component('ATableSummaryRow', Table.Summary.Row);
  app.component('ATableSummaryCell', Table.Summary.Cell);
  registerResizableTable(app);
}
