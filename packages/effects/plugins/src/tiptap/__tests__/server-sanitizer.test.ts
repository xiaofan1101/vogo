import { readFileSync, writeFileSync } from 'node:fs';

import { Editor } from '@tiptap/vue-3';
import { describe, expect, it } from 'vitest';

import { createDefaultTiptapExtensions } from '../extensions';
import { createToolbarGroups } from '../toolbar';

// 生成模块的服务端按白名单清洗富文本（apps/server/internal/library/genfield）。
// 这里记录默认编辑器每种工具产出的 HTML，服务端测试要求清洗后逐字不变。
// 不能用 import.meta.url：happy-dom 测试环境下它是 http 协议。
// 相对路径：__tests__ → tiptap → src → plugins → effects → packages → 仓库根目录。
const fixture = `${import.meta.dirname}/../../../../../../apps/server/internal/library/genfield/testdata/editor-documents.txt`;

function editorDocuments() {
  const palettes = createToolbarGroups()
    .flat()
    .flatMap((action) => (action.palette ? [action.palette] : []));
  const editor = new Editor({ extensions: createDefaultTiptapExtensions() });
  const documents: string[] = [];
  const run = (html: string, apply: (editor: Editor) => void = () => {}) => {
    editor.commands.setContent(html);
    editor.commands.selectAll();
    apply(editor);
    documents.push(editor.getHTML());
  };
  for (const palette of palettes) {
    for (const color of palette.colors) {
      run('<p>text</p>', (target) => palette.apply(target, color));
    }
  }
  for (const align of ['left', 'center', 'right'] as const) {
    run('<p>text</p><h2>title</h2>', (target) =>
      target.chain().setTextAlign(align).run(),
    );
  }
  for (const href of [
    'https://example.com/a?b=1&c=2',
    'mailto:a@example.com',
    'tel:+8613800000000',
  ]) {
    run('<p>link</p>', (target) => target.chain().setLink({ href }).run());
  }
  for (const src of [
    'https://example.com/a.png',
    'data:image/png;base64,iVBORw0KGgo=',
  ]) {
    run('<p>image</p>', (target) => target.chain().setImage({ src }).run());
  }
  run('<ol start="3"><li><p>item</p></li></ol><ul><li><p>item</p></li></ul>');
  run(
    '<pre><code class="language-go">x := 1</code></pre><pre><code>plain</code></pre>',
  );
  run(
    '<p><strong>b</strong><em>i</em><u>u</u><s>s</s><code>c</code>x<br>y</p><blockquote><p>q</p></blockquote><hr><h1>1</h1><h3>3</h3><h4>4</h4>',
  );
  editor.destroy();
  return `${documents.join('\n')}\n`;
}

describe('default editor output kept by the server sanitizer', () => {
  it('matches the documents the server sanitizer test checks', () => {
    const documents = editorDocuments();
    if (process.env.VOGO_UPDATE_GOLDEN === '1') {
      writeFileSync(fixture, documents);
    }
    expect(documents).toBe(readFileSync(fixture, 'utf8'));
  });

  it('reads the sanitized documents back without changing them', () => {
    const editor = new Editor({ extensions: createDefaultTiptapExtensions() });
    for (const document of readFileSync(fixture, 'utf8').trim().split('\n')) {
      // 服务端重新序列化 style 时省略结尾的分号。
      editor.commands.setContent(document.replaceAll(';"', '"'));
      expect(editor.getHTML()).toBe(document);
    }
    editor.destroy();
  });
});
