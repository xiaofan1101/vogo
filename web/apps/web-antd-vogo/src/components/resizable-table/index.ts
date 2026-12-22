import type { App } from 'vue';

import { resizableColumnsDirective } from './native-column-resize';
import ResizableTable from './resizable-table.vue';

/**
 * 全局注册项目的表格和原生表格指令：
 * - 模板里的 <a-table> 最终按 'ATable' 查找组件，先按字段权限去掉看不到的列，再加上拖动列宽；
 * - 原生 <table> 加 v-resizable-columns 指令。
 */
export function registerResizableTable(app: App) {
  app.component('ATable', ResizableTable);
  app.directive('resizable-columns', resizableColumnsDirective);
}
