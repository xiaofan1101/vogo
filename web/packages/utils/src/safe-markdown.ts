import { escapeHtml, highlightCode } from './safe-markdown-highlight';

// 站内路径只认单个 `/` 开头：`//host` 和 `/\host` 会被浏览器当成外站地址。
const SAFE_LINK = /^(?:https?:|mailto:|\/(?![/\\])|#)/i;

// 图片只从 https 或站内加载。
const SAFE_IMAGE = /^(?:https:\/\/|\/(?![/\\]))/i;

/** 行内记号的占位界符：用私用区字符而不是控制字符，正文里几乎不会出现。 */
const TOKEN_MARK = '\uE000';

function renderInline(value: string) {
  const tokens: string[] = [];
  /** 把占位换回对应的 HTML。只能用在元素内容里，不能用在属性值里。 */
  const restore = (html: string) =>
    html.replaceAll(
      /\uE000(\d+)\uE000/g,
      (_match, index: string) => tokens[Number(index)] || '',
    );
  // 先去掉原文里的界符，占位只可能由下面几步产生；图片说明和地址都不匹配含占位的内容，占位进不了属性值。
  const tokenized = value
    .replaceAll(TOKEN_MARK, '')
    .replaceAll(/`([^`\n]+)`/g, (_match, code: string) => {
      const token = `${TOKEN_MARK}${tokens.length}${TOKEN_MARK}`;
      tokens.push(`<code>${escapeHtml(code)}</code>`);
      return token;
    })
    // 图片和链接的写法只差一个 `!`，先认图片；两条规则的线性时间依据相同，见下。
    .replaceAll(
      /!\[([^[\]\n\uE000]*)\]\(((?:[^()\s\uE000]|\([^()\s\uE000]*\))+)\)/g,
      (_match, alt: string, src: string) => {
        const token = `${TOKEN_MARK}${tokens.length}${TOKEN_MARK}`;
        tokens.push(
          SAFE_IMAGE.test(src)
            ? `<img alt="${escapeHtml(alt)}" loading="lazy" src="${escapeHtml(src)}">`
            : escapeHtml(alt),
        );
        return token;
      },
    )
    // 标签不含 `[`，地址只允许一层成对括号（两种分支的首字符互斥）：每个 `[` 只向后扫到下一个定界符，
    // 正文最长 20 万字符时仍是线性时间。
    .replaceAll(
      /\[([^[\]\n]+)\]\(((?:[^()\s\uE000]|\([^()\s\uE000]*\))+)\)/g,
      (_match, label: string, href: string) => {
        const token = `${TOKEN_MARK}${tokens.length}${TOKEN_MARK}`;
        // 链接文字里可以有行内代码和图片。
        const content = restore(escapeHtml(label));
        if (!SAFE_LINK.test(href)) {
          tokens.push(content);
          return token;
        }
        const external = /^https?:/i.test(href);
        tokens.push(
          `<a href="${escapeHtml(href)}"${external ? ' rel="noopener noreferrer" target="_blank"' : ''}>${content}</a>`,
        );
        return token;
      },
    );

  const html = escapeHtml(tokenized)
    .replaceAll(/\*\*([^*\n]+)\*\*/g, '<strong>$1</strong>')
    .replaceAll(/__([^_\n]+)__/g, '<strong>$1</strong>')
    .replaceAll(/(?<!\*)\*([^*\n]+)\*(?!\*)/g, '<em>$1</em>')
    .replaceAll(/(?<!_)_([^_\n]+)_(?!_)/g, '<em>$1</em>');

  return restore(html);
}

/** 表格最多的列数，超过时按普通文字显示。 */
const TABLE_MAX_COLUMNS = 30;

function tableCells(line: string) {
  return line
    .trim()
    .replace(/^\|/, '')
    .replace(/(?<!\\)\|$/, '')
    .split(/(?<!\\)\|/)
    .map((cell) => cell.trim().replaceAll(String.raw`\|`, '|'));
}

/** 表头下面一行是 `| --- | :---: |` 且列数与表头相同，才是表格。返回每列的对齐方式。 */
function tableAlignments(header: string, delimiter: string | undefined) {
  if (!header.includes('|') || !delimiter || !/^[\s|:-]+$/.test(delimiter))
    return undefined;
  const cells = tableCells(delimiter);
  if (
    cells.length > TABLE_MAX_COLUMNS ||
    cells.length !== tableCells(header).length
  )
    return undefined;
  if (!cells.every((cell) => /^:?-+:?$/.test(cell))) return undefined;
  return cells.map((cell) => {
    if (cell.endsWith(':')) return cell.startsWith(':') ? 'center' : 'end';
    return '';
  });
}

function renderTable(rows: string[], alignments: string[], attributes: string) {
  const [header = '', ...body] = rows;
  const renderRow = (line: string, tag: 'td' | 'th') => {
    const cells = tableCells(line).slice(0, alignments.length);
    const html = cells.map((cell, column) => {
      const align = alignments[column];
      const open = align ? `${tag} style="text-align:${align}"` : tag;
      return `<${open}>${renderInline(cell)}</${tag}>`;
    });
    // 缺的格子合成一格：逐格补空会让很多个短行放大成几十倍的输出。
    const missing = alignments.length - cells.length;
    if (missing > 0) html.push(`<${tag} colspan="${missing}"></${tag}>`);
    return `<tr>${html.join('')}</tr>`;
  };
  return (
    `<div class="markdown-table"${attributes}><table><thead>${renderRow(header, 'th')}</thead>` +
    `<tbody>${body.map((line) => renderRow(line, 'td')).join('')}</tbody></table></div>`
  );
}

/** 标题的锚点：文字转小写，标点和空白换成连字符；加前缀，避免与页面上别的元素重名。 */
function headingAnchor(text: string, used: Map<string, number>) {
  const base = `h-${text.toLowerCase().replaceAll(/[^\p{L}\p{N}]+/gu, '-')}`;
  const count = used.get(base) ?? 0;
  used.set(base, count + 1);
  return count === 0 ? base : `${base}-${count}`;
}

const ALERT = /^\[!(caution|important|note|tip|warning)\]\s*(.*)$/i;

/** 连续的引用行合成一块；第一行写 `[!TIP] 标题` 时是提示块，标题可以省略。 */
function renderQuote(lines: string[], attributes: string) {
  const alert = ALERT.exec(lines[0]?.trim() ?? '');
  if (!alert) {
    return `<blockquote${attributes}>${lines.map((line) => renderInline(line)).join('<br>')}</blockquote>`;
  }
  const kind = (alert[1] ?? '').toLowerCase();
  const title = alert[2] ? `<strong>${renderInline(alert[2])}</strong>` : '';
  const body = lines
    .slice(1)
    .map((line) => renderInline(line))
    .join('<br>');
  return `<blockquote class="markdown-alert" data-alert="${kind}"${attributes}>${title}<p>${body}</p></blockquote>`;
}

export interface SafeMarkdownOptions {
  /** 文档排版：标题带锚点（供页内目录跳转），代码块标出语言并着色。 */
  document?: boolean;
  /** 给每块内容（段落、标题、列表及其每一项、引用、代码块）加 data-source-line，值是它在原文里的起始行（从 0 数），供编辑器对齐滚动。 */
  sourceLines?: boolean;
}

/**
 * Renders the intentionally small Markdown subset used by the CMS and notices.
 * Raw HTML is always escaped and unsafe link schemes are rendered as plain text.
 */
export function renderSafeMarkdown(
  markdown: string,
  options: SafeMarkdownOptions = {},
) {
  // Unicode 行分隔符 U+2028 / U+2029 也按换行拆开：`.` 不匹配它们，留在行内会让 `.+$` 在行尾失败并反复回溯。
  const lines = (markdown || '')
    .replaceAll(/\r\n?|[\u2028\u2029]/g, '\n')
    .split('\n');
  const output: string[] = [];
  let paragraph: string[] = [];
  let paragraphStart = 0;
  let listItems: { line: number; text: string }[] = [];
  let listTag: '' | 'ol' | 'ul' = '';
  let codeLines: string[] = [];
  let codeLanguage = '';
  let codeStart = 0;
  let inCode = false;
  let quoteLines: string[] = [];
  let quoteStart = 0;
  let tableEnd = 0;
  const anchors = new Map<string, number>();
  const sourceLine = (line: number) =>
    options.sourceLines ? ` data-source-line="${line}"` : '';

  function flushParagraph() {
    if (paragraph.length > 0) {
      output.push(
        `<p${sourceLine(paragraphStart)}>${paragraph.map((line) => renderInline(line)).join('<br>')}</p>`,
      );
      paragraph = [];
    }
  }

  function flushList() {
    if (listTag) {
      const items = listItems
        .map(
          (item) =>
            `<li${sourceLine(item.line)}>${renderInline(item.text)}</li>`,
        )
        .join('');
      output.push(
        `<${listTag}${sourceLine(listItems[0]?.line ?? 0)}>${items}</${listTag}>`,
      );
      listItems = [];
      listTag = '';
    }
  }

  function flushQuote() {
    if (quoteLines.length === 0) return;
    output.push(renderQuote(quoteLines, sourceLine(quoteStart)));
    quoteLines = [];
  }

  function flushCode() {
    const source = codeLines.join('\n');
    const languageClass = codeLanguage
      ? ` class="language-${escapeHtml(codeLanguage)}"`
      : '';
    const label =
      options.document && codeLanguage
        ? ` data-language="${escapeHtml(codeLanguage)}"`
        : '';
    const code = options.document
      ? highlightCode(source, codeLanguage)
      : escapeHtml(source);
    output.push(
      `<pre${label}${sourceLine(codeStart)}><code${languageClass}>${code}</code></pre>`,
    );
    codeLines = [];
    codeLanguage = '';
    inCode = false;
  }

  /** 从 index 开始是表格时整块输出，返回表格后面一行的行号；不是表格时返回 undefined。 */
  function takeTable(index: number) {
    const alignments = tableAlignments(lines[index] ?? '', lines[index + 1]);
    if (!alignments) return undefined;
    flushParagraph();
    flushList();
    let end = index + 2;
    while (lines[end]?.includes('|')) end += 1;
    const rows = [lines[index] ?? '', ...lines.slice(index + 2, end)];
    output.push(renderTable(rows, alignments, sourceLine(index)));
    return end;
  }

  for (const [index, line] of lines.entries()) {
    if (index < tableEnd) continue;
    // 先去掉行尾空白再匹配，两段空白不会相邻，避免二次方回溯。
    const fence = line.trimEnd().match(/^```[ \t]*([\w+-]*)$/);
    if (fence) {
      flushParagraph();
      flushList();
      flushQuote();
      if (inCode) {
        flushCode();
      } else {
        inCode = true;
        codeLanguage = fence[1] || '';
        codeStart = index;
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
    if (!quote) flushQuote();
    const nextTableEnd = takeTable(index);
    if (nextTableEnd) {
      tableEnd = nextTableEnd;
    } else if (/^(?:-{3,}|\*{3,}|_{3,})$/.test(line.trim())) {
      flushParagraph();
      flushList();
      output.push(`<hr${sourceLine(index)}>`);
    } else if (!line.trim()) {
      flushParagraph();
      flushList();
    } else if (heading) {
      flushParagraph();
      flushList();
      const level = heading[1]?.length || 1;
      const text = heading[2] || '';
      const id = options.document
        ? ` id="${escapeHtml(headingAnchor(text, anchors))}"`
        : '';
      output.push(
        `<h${level}${id}${sourceLine(index)}>${renderInline(text)}</h${level}>`,
      );
    } else if (unordered || ordered) {
      flushParagraph();
      const nextTag = unordered ? 'ul' : 'ol';
      if (listTag && listTag !== nextTag) flushList();
      listTag = nextTag;
      listItems.push({
        line: index,
        text: (unordered?.[1] || ordered?.[1] || '').trim(),
      });
    } else if (quote) {
      flushParagraph();
      flushList();
      if (quoteLines.length === 0) quoteStart = index;
      quoteLines.push(quote[1] || '');
    } else {
      flushList();
      if (paragraph.length === 0) paragraphStart = index;
      paragraph.push(line);
    }
  }

  if (inCode) flushCode();
  flushQuote();
  flushParagraph();
  flushList();
  return output.join('\n');
}
