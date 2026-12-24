const COPIED_MS = 1500;

/** 给正文里的每个代码块加「复制」按钮。正文由 v-html 输出，按钮在渲染后补上；已有按钮的跳过。 */
export function addCopyButtons(container: HTMLElement, labels: { copied: string; copy: string }) {
  for (const block of container.querySelectorAll('pre')) {
    if (block.querySelector('.code-copy')) continue;
    const code = block.querySelector('code');
    if (!code) continue;
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'code-copy';
    button.setAttribute('aria-label', labels.copy);
    button.title = labels.copy;
    button.addEventListener('click', async () => {
      try {
        await navigator.clipboard.writeText(code.textContent);
      } catch {
        // 没有剪贴板权限（如 http 页面）时选中代码，读者可以自己按复制键。
        getSelection()?.selectAllChildren(code);
        return;
      }
      button.dataset.copied = labels.copied;
      setTimeout(() => delete button.dataset.copied, COPIED_MS);
    });
    block.append(button);
  }
}
