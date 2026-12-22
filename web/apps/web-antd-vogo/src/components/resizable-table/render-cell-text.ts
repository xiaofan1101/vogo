import type { TableProps } from 'ant-design-vue';

import { cloneVNode, h, isVNode, Text } from 'vue';

// 复合列里每个独立的文字行各自省略。同行的标签、按钮、图标和嵌套组件由页面布局。
function textLine(node: unknown, single: boolean) {
  if (
    !isVNode(node) ||
    (node.type !== 'div' && !(single && node.type === 'span')) ||
    typeof node.children !== 'string' ||
    node.dirs ||
    node.props?.onClick ||
    node.props?.role
  )
    return node;
  return cloneVNode(node, {
    class: 'block truncate',
    title: node.props?.title ?? node.children,
  });
}

// Ant Design 先执行 customRender 和 bodyCell，再传入最终显示的内容。
// 不从 record 读取原始字段，确保格式化、脱敏和字段权限对悬浮提示同样生效。
export const renderCellText: NonNullable<TableProps['transformCellText']> = ({ column, text }) => {
  if (
    !column ||
    column.key === 'action' ||
    column.dataIndex === 'action' ||
    column.ellipsis === false ||
    typeof column.ellipsis === 'object'
  )
    return text;
  if (Array.isArray(text) && text.length !== 1) {
    return text.map((child) => textLine(child, false));
  }
  const node = Array.isArray(text) ? text[0] : text;
  const value = isVNode(node) && node.type === Text ? node.children : node;
  if (typeof value !== 'string' && typeof value !== 'number') return textLine(node, true);
  // 显式开启 ellipsis 的纯文本由 Ant Design 自己显示提示。
  if (column.ellipsis) return text;
  return h('span', { class: 'block truncate', title: String(value) }, String(value));
};
