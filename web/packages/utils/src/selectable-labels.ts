/** 点击会切换选中状态的 label（复选框、单选框）不处理，单击照样切换。 */
const TOGGLE_CONTROL = 'input[type="checkbox"], input[type="radio"]';
/** 点在输入框、按钮等控件本身上的不处理。 */
const CONTROL = 'input, textarea, select, button';

/**
 * 让表单项名称（label）可以双击或拖选后复制，后台和门户都在启动时调用一次。
 *
 * 浏览器把点击 label 当作点击它关联的输入框（for 指定的，或包在 label 里的），Ant Design 的表单项名称也会在点击时
 * 自己聚焦输入框：焦点移到输入框，刚选中的名称文字随之消失。名称里已经有选中的文字时，取消这次点击的默认行为、
 * 不再往下传，保留选中；没选文字的普通单击照样聚焦输入框。
 * 双击时浏览器只选中一个词（中文常常只有两个字），这里扩展到被双击的整段名称文字；名称后面的标签等其他元素不选进来。
 * reka-ui 的 Label（Vben 表单的名称）在双击的第二次按下时取消默认行为来防止选中文字，这一次按下不再传给它。
 */
export function setupSelectableLabels(target: Document = document): () => void {
  const selectableLabel = (event: MouseEvent) => {
    const element = event.target as Element | null;
    const label = element?.closest?.('label');
    if (
      !label ||
      element?.closest(CONTROL) ||
      label.querySelector(TOGGLE_CONTROL)
    ) {
      return undefined;
    }
    return label;
  };

  const labelWithSelection = (event: MouseEvent) => {
    const label = selectableLabel(event);
    if (!label) return undefined;
    const selection = target.getSelection();
    if (!selection || selection.isCollapsed) return undefined;
    const inLabel =
      label.contains(selection.anchorNode) ||
      label.contains(selection.focusNode);
    return inLabel ? { label, selection } : undefined;
  };

  const onMouseDown = (event: MouseEvent) => {
    if (event.detail > 1 && selectableLabel(event)) event.stopPropagation();
  };

  const onClick = (event: MouseEvent) => {
    if (!labelWithSelection(event)) return;
    event.preventDefault();
    event.stopPropagation();
  };

  const onDoubleClick = (event: MouseEvent) => {
    const selected = labelWithSelection(event);
    const text = selected?.selection.anchorNode;
    if (
      !selected ||
      text?.nodeType !== Node.TEXT_NODE ||
      !selected.label.contains(text)
    )
      return;
    const range = target.createRange();
    range.selectNodeContents(text);
    selected.selection.removeAllRanges();
    selected.selection.addRange(range);
  };

  target.addEventListener('mousedown', onMouseDown, true);
  target.addEventListener('click', onClick, true);
  target.addEventListener('dblclick', onDoubleClick, true);
  return () => {
    target.removeEventListener('mousedown', onMouseDown, true);
    target.removeEventListener('click', onClick, true);
    target.removeEventListener('dblclick', onDoubleClick, true);
  };
}
