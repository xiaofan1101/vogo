import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import { setupSelectableLabels } from '../selectable-labels';

let teardown: () => void;

function render(html: string) {
  document.body.innerHTML = html;
}

/** 选中元素里的全部文字，就像双击或拖选后的效果。 */
function selectTextOf(element: Element) {
  const range = document.createRange();
  range.selectNodeContents(element);
  const selection = window.getSelection()!;
  selection.removeAllRanges();
  selection.addRange(range);
}

/** 浏览器双击中文时只选中一个词，例如「入口」。 */
function selectWord(text: Node, start: number, end: number) {
  const range = document.createRange();
  range.setStart(text, start);
  range.setEnd(text, end);
  const selection = window.getSelection()!;
  selection.removeAllRanges();
  selection.addRange(range);
}

function doubleClick(element: Element) {
  element.dispatchEvent(
    new MouseEvent('dblclick', { bubbles: true, cancelable: true }),
  );
}

function click(element: Element) {
  const event = new MouseEvent('click', { bubbles: true, cancelable: true });
  element.dispatchEvent(event);
  return event;
}

beforeEach(() => {
  teardown = setupSelectableLabels();
});

afterEach(() => {
  teardown();
  window.getSelection()?.removeAllRanges();
  document.body.innerHTML = '';
});

describe('selectable form labels', () => {
  it('keeps the selected text of a form label instead of jumping to its input', () => {
    render('<label for="code">二次验证动态码</label><input id="code" />');
    const label = document.querySelector('label')!;
    selectTextOf(label);

    expect(click(label).defaultPrevented).toBe(true);
    expect(window.getSelection()?.toString()).toBe('二次验证动态码');
  });

  it('keeps the selection from click handlers on the label that focus the input themselves', () => {
    render('<label for="code">二次验证动态码</label><input id="code" />');
    const label = document.querySelector('label')!;
    let focusedByHandler = false;
    // Ant Design 的表单项名称在点击时会自己聚焦输入框，不看默认行为是否已取消。
    label.addEventListener('click', () => {
      focusedByHandler = true;
    });
    selectTextOf(label);

    click(label);

    expect(focusedByHandler).toBe(false);
  });

  it('selects the whole name on double click instead of the browser word', () => {
    render(
      '<label for="code">二次验证动态码<span>默认值</span></label><input id="code" />',
    );
    const label = document.querySelector('label')!;
    const text = label.firstChild!;
    // 浏览器双击中文只选中一个词，例如「验证」。
    const word = document.createRange();
    word.setStart(text, 2);
    word.setEnd(text, 4);
    window.getSelection()!.removeAllRanges();
    window.getSelection()!.addRange(word);

    label.dispatchEvent(
      new MouseEvent('dblclick', { bubbles: true, cancelable: true }),
    );

    expect(window.getSelection()?.toString()).toBe('二次验证动态码');
  });

  it('keeps the selection in a label that wraps its input, as the member portal writes them', () => {
    render('<label>昵称<input /></label>');
    const label = document.querySelector('label')!;
    selectTextOf(label);

    expect(click(label).defaultPrevented).toBe(true);
  });

  it('selects the whole name on double click in a label that wraps its input', () => {
    render('<label>昵称<input /></label>');
    const label = document.querySelector('label')!;
    selectWord(label.firstChild!, 0, 1);

    doubleClick(label);

    expect(window.getSelection()?.toString()).toBe('昵称');
  });

  it('selects the whole name on double click in a label that is not linked to an input', () => {
    render('<label>显示后台入口<span>默认值</span></label>');
    const label = document.querySelector('label')!;
    selectWord(label.firstChild!, 4, 6);

    doubleClick(label);

    expect(window.getSelection()?.toString()).toBe('显示后台入口');
  });

  it('leaves clicks inside the wrapped input alone', () => {
    render('<label>昵称<input /></label>');
    selectTextOf(document.querySelector('label')!);

    expect(click(document.querySelector('input')!).defaultPrevented).toBe(
      false,
    );
  });

  it('keeps label components from blocking the double-click selection', () => {
    render('<label for="code">旧密码</label><input id="code" />');
    const label = document.querySelector('label')!;
    // reka-ui 的 Label（Vben 表单的名称）在双击的第二次按下时取消默认行为，浏览器就不会选中文字。
    label.addEventListener('mousedown', (event) => {
      if (event.detail > 1) event.preventDefault();
    });

    const secondPress = new MouseEvent('mousedown', {
      bubbles: true,
      cancelable: true,
      detail: 2,
    });
    label.dispatchEvent(secondPress);
    const firstPress = new MouseEvent('mousedown', {
      bubbles: true,
      cancelable: true,
      detail: 1,
    });
    label.dispatchEvent(firstPress);

    expect(secondPress.defaultPrevented).toBe(false);
    expect(firstPress.defaultPrevented).toBe(false);
  });

  it('still focuses the input on a plain click without a selection', () => {
    render('<label for="code">二次验证动态码</label><input id="code" />');

    expect(click(document.querySelector('label')!).defaultPrevented).toBe(
      false,
    );
  });

  it('leaves checkbox labels alone so a click still toggles them', () => {
    render(
      '<label class="ant-checkbox-wrapper"><span><input type="checkbox" /></span><span>记住账号</span></label>',
    );
    const label = document.querySelector('label')!;
    selectTextOf(label.querySelectorAll('span')[1]!);

    expect(click(label).defaultPrevented).toBe(false);
  });

  it('ignores a selection elsewhere on the page', () => {
    render(
      '<p>说明文字</p><label for="code">二次验证动态码</label><input id="code" />',
    );
    selectTextOf(document.querySelector('p')!);

    expect(click(document.querySelector('label')!).defaultPrevented).toBe(
      false,
    );
  });

  it('stops listening after teardown', () => {
    teardown();
    render('<label for="code">二次验证动态码</label><input id="code" />');
    const label = document.querySelector('label')!;
    selectTextOf(label);

    expect(click(label).defaultPrevented).toBe(false);
    teardown = () => {};
  });
});
