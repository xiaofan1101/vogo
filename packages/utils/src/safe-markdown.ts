// 站内路径只认单个 `/` 开头：`//host` 和 `/\host` 会被浏览器当成外站地址。
const SAFE_LINK = /^(?:https?:|mailto:|\/(?![/\\])|#)/i;

function escapeHtml(value: string) {
  return value.replace(/[&<>"']/g, (character) => {
    const entities: Record<string, string> = {
      '&': '&amp;',
      '"': '&quot;',
      "'": '&#39;',
      '<': '&lt;',
      '>': '&gt;',
    };
    return entities[character] || character;
  });
}

function renderInline(value: string) {
  const tokens: string[] = [];
  const tokenized = value
    .replace(/`([^`\n]+)`/g, (_match, code: string) => {
      const token = `\u0000${tokens.length}\u0000`;
      tokens.push(`<code>${escapeHtml(code)}</code>`);
      return token;
    })
    // 标签不含 `[`，地址只允许一层成对括号（两种分支的首字符互斥）：每个 `[` 只向后扫到下一个定界符，
    // 正文最长 20 万字符时仍是线性时间。
    .replace(
      /\[([^[\]\n]+)\]\(((?:[^()\s]|\([^()\s]*\))+)\)/g,
      (_match, label: string, href: string) => {
        const token = `\u0000${tokens.length}\u0000`;
        if (!SAFE_LINK.test(href)) {
          tokens.push(escapeHtml(label));
          return token;
        }
        const external = /^https?:/i.test(href);
        tokens.push(
          `<a href="${escapeHtml(href)}"${external ? ' rel="noopener noreferrer" target="_blank"' : ''}>${escapeHtml(label)}</a>`,
        );
        return token;
      },
    );

  let html = escapeHtml(tokenized)
    .replace(/\*\*([^*\n]+)\*\*/g, '<strong>$1</strong>')
    .replace(/__([^_\n]+)__/g, '<strong>$1</strong>')
    .replace(/(?<!\*)\*([^*\n]+)\*(?!\*)/g, '<em>$1</em>')
    .replace(/(?<!_)_([^_\n]+)_(?!_)/g, '<em>$1</em>');

  html = html.replace(/\u0000(\d+)\u0000/g, (_match, index: string) => tokens[Number(index)] || '');
  return html;
}

/**
 * Renders the intentionally small Markdown subset used by the CMS and notices.
 * Raw HTML is always escaped and unsafe link schemes are rendered as plain text.
 */
export function renderSafeMarkdown(markdown: string) {
  // Unicode 行分隔符 U+2028 / U+2029 也按换行拆开：`.` 不匹配它们，留在行内会让 `.+$` 在行尾失败并反复回溯。
  const lines = String(markdown || '')
    .replace(/\r\n?|[\u2028\u2029]/g, '\n')
    .split('\n');
  const output: string[] = [];
  let paragraph: string[] = [];
  let listItems: string[] = [];
  let listTag: '' | 'ol' | 'ul' = '';
  let codeLines: string[] = [];
  let codeLanguage = '';
  let inCode = false;

  function flushParagraph() {
    if (paragraph.length > 0) {
      output.push(`<p>${paragraph.map(renderInline).join('<br>')}</p>`);
      paragraph = [];
    }
  }

  function flushList() {
    if (listTag) {
      output.push(
        `<${listTag}>${listItems.map((item) => `<li>${renderInline(item)}</li>`).join('')}</${listTag}>`,
      );
      listItems = [];
      listTag = '';
    }
  }

  for (const line of lines) {
    // 先去掉行尾空白再匹配，两段空白不会相邻，避免二次方回溯。
    const fence = line.trimEnd().match(/^```[ \t]*([\w+-]*)$/);
    if (fence) {
      flushParagraph();
      flushList();
      if (inCode) {
        const languageClass = codeLanguage ? ` class="language-${escapeHtml(codeLanguage)}"` : '';
        output.push(`<pre><code${languageClass}>${escapeHtml(codeLines.join('\n'))}</code></pre>`);
        codeLines = [];
        codeLanguage = '';
        inCode = false;
      } else {
        inCode = true;
        codeLanguage = fence[1] || '';
      }
      continue;
    }
    if (inCode) {
      codeLines.push(line);
      continue;
    }

    // 行尾用 `[\s\S]+$`：任何字符都能匹配到行尾，空白和正文两段重叠也不会因 `$` 失败而回溯。
    const heading = line.match(/^(#{1,6})\s+([\s\S]+)$/);
    const unordered = line.match(/^\s*[-*+]\s+([\s\S]+)$/);
    const ordered = line.match(/^\s*\d+[.)]\s+([\s\S]+)$/);
    const quote = line.match(/^>\s?(.*)$/);
    if (!line.trim()) {
      flushParagraph();
      flushList();
    } else if (heading) {
      flushParagraph();
      flushList();
      const level = heading[1]?.length || 1;
      output.push(`<h${level}>${renderInline(heading[2] || '')}</h${level}>`);
    } else if (unordered || ordered) {
      flushParagraph();
      const nextTag = unordered ? 'ul' : 'ol';
      if (listTag && listTag !== nextTag) flushList();
      listTag = nextTag;
      listItems.push((unordered?.[1] || ordered?.[1] || '').trim());
    } else if (quote) {
      flushParagraph();
      flushList();
      output.push(`<blockquote>${renderInline(quote[1] || '')}</blockquote>`);
    } else {
      flushList();
      paragraph.push(line);
    }
  }

  if (inCode) {
    const languageClass = codeLanguage ? ` class="language-${escapeHtml(codeLanguage)}"` : '';
    output.push(`<pre><code${languageClass}>${escapeHtml(codeLines.join('\n'))}</code></pre>`);
  }
  flushParagraph();
  flushList();
  return output.join('\n');
}
