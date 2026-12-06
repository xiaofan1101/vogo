/**
 * 让表单项名称（关联了输入框的 label[for]）可以双击或拖选后复制。
 *
 * 浏览器把点击 label 当作点击它关联的输入框，Ant Design 的表单项名称也会在点击时自己聚焦输入框：焦点移到输入框，
 * 刚选中的名称文字随之消失。名称里已经有选中的文字时，取消这次点击的默认行为、不再往下传，保留选中；
 * 没选文字的普通单击照样聚焦输入框。双击时浏览器只选中一个词（中文常常只有两个字），这里扩展到被双击的整段名称文字。
 * 复选框、单选框那种把输入框包在里面的 label 没有 for，不处理，单击照样切换。
 */
export function setupSelectableLabels(target: Document = document): () => void {
  const labelWithSelection = (event: MouseEvent) => {
    const label = (event.target as Element | null)?.closest?.('label[for]');
    const selection = target.getSelection();
    if (!label || !selection || selection.isCollapsed) return undefined;
    const inLabel = label.contains(selection.anchorNode) || label.contains(selection.focusNode);
    return inLabel ? { label, selection } : undefined;
  };

  const onClick = (event: MouseEvent) => {
    if (!labelWithSelection(event)) return;
    event.preventDefault();
    event.stopPropagation();
  };

  const onDoubleClick = (event: MouseEvent) => {
    const selected = labelWithSelection(event);
    const text = selected?.selection.anchorNode;
    if (!selected || text?.nodeType !== Node.TEXT_NODE || !selected.label.contains(text)) return;
    const range = target.createRange();
    range.selectNodeContents(text);
    selected.selection.removeAllRanges();
    selected.selection.addRange(range);
  };

  target.addEventListener('click', onClick, true);
  target.addEventListener('dblclick', onDoubleClick, true);
  return () => {
    target.removeEventListener('click', onClick, true);
    target.removeEventListener('dblclick', onDoubleClick, true);
  };
}
