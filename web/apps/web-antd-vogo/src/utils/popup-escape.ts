const OPEN_PICKER_PANEL = '.ant-picker-dropdown:not(.ant-picker-dropdown-hidden)';

/** 按键所在的、面板正展开的下拉框或日期选择框。 */
function openTrigger(target: Element) {
  const select = target.closest('.ant-select-open');
  if (select) return select;
  return document.querySelector(OPEN_PICKER_PANEL) ? target.closest('.ant-picker') : null;
}

/**
 * 下拉框或日期面板展开时按 Esc 只收起面板。ant-design-vue 没有拦住这次按键，弹窗和抽屉也会收到并关闭，
 * 已填的内容就丢了。组件自己处理完之后，在触发框上停止冒泡。
 */
export function installPopupEscapeGuard() {
  document.addEventListener(
    'keydown',
    (event) => {
      if (event.key !== 'Escape' || !(event.target instanceof Element)) return;
      openTrigger(event.target)?.addEventListener(
        'keydown',
        (current) => {
          if (current === event) current.stopPropagation();
        },
        { once: true },
      );
    },
    { capture: true },
  );
}
