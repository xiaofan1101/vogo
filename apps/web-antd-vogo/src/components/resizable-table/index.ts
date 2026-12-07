import type { App } from 'vue';

import { resizableColumnsDirective } from './native-column-resize';
import ResizableTable from './resizable-table.vue';

/**
 * 让项目里所有列表都能拖动列宽，在 app.use(Antd) 之后调用：
 * - 模板里的 <a-table> 最终按 'ATable' 查找组件，这里用项目的表格替换 Ant Design 注册的 'ATable'，
 *   全部页面的表格都会先按字段权限去掉看不到的列、再加上拖动列宽，不用逐个改页面；
 * - 原生 <table> 加 v-resizable-columns 指令。
 */
export function registerResizableTable(app: App) {
  app.component('ATable', ResizableTable);
  app.directive('resizable-columns', resizableColumnsDirective);
}
