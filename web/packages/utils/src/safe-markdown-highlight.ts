export function escapeHtml(value: string) {
  return value.replaceAll(/[&<>"']/g, (character) => {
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

type CommentStyle = 'dash' | 'hash' | 'markup' | 'slash';

const COMMENTS: Record<CommentStyle, string> = {
  dash: String.raw`--[^\n]*`,
  hash: String.raw`(?<![^\s])#[^\n]*`,
  markup: String.raw`<!--[\s\S]*?(?:-->|$)`,
  slash: String.raw`\/\/[^\n]*|\/\*[\s\S]*?(?:\*\/|$)`,
};

const COMMENT_STYLES: Record<string, CommentStyle> = {
  bash: 'hash',
  css: 'slash',
  dockerfile: 'hash',
  go: 'slash',
  html: 'markup',
  java: 'slash',
  javascript: 'slash',
  js: 'slash',
  json: 'slash',
  nginx: 'hash',
  py: 'hash',
  python: 'hash',
  sh: 'hash',
  shell: 'hash',
  sql: 'dash',
  toml: 'hash',
  ts: 'slash',
  typescript: 'slash',
  vue: 'markup',
  xml: 'markup',
  yaml: 'hash',
  yml: 'hash',
};

const SHELL_LANGUAGES = new Set(['bash', 'sh', 'shell']);

const KEYWORDS = new Set(
  (
    'as async await break case catch class const continue def default defer del do elif else enum except export ' +
    'extends false finally for from func function go if implements import in interface is lambda let map new nil None ' +
    'not null or package pass private public raise range return select static struct switch then this throw true True ' +
    'False try type typeof undefined var void while with yield fi done esac ' +
    'add all alter and by create delete desc distinct drop group having insert into join left limit on order set ' +
    'table update values where begin commit'
  ).split(' '),
);

/**
 * 每个分支都吃掉自己匹配到的字符，字符串和注释没有结尾时直接吃到行尾或末尾，不回头重试：
 * 任意输入都是线性时间。
 */
function tokenPattern(style: CommentStyle) {
  return new RegExp(
    [
      `(?<comment>${COMMENTS[style]})`,
      String.raw`(?<string>"(?:[^"\\\n]|\\.)*"?|'(?:[^'\\\n]|\\.)*'?|\x60(?:[^\x60\\]|\\[\s\S])*\x60?)`,
      String.raw`(?<flag>(?<=\s)--?[A-Za-z][\w-]*)`,
      String.raw`(?<number>\b\d[\w.]*)`,
      String.raw`(?<word>[A-Za-z_$][\w$]*)`,
    ].join('|'),
    'g',
  );
}

const SHELL_KEYWORDS = new Set(
  'case do done elif else esac export fi for function if in then until while'.split(
    ' ',
  ),
);

function wordClass(
  source: string,
  start: number,
  word: string,
  shell: boolean,
) {
  const previous = source[start - 1] ?? '\n';
  if (shell) {
    // 行首的词是命令；参数、路径里的词（如 sql/public.sql）不当关键字。
    if (previous === '\n') return 'function';
    return /\s/.test(previous) && SHELL_KEYWORDS.has(word) ? 'keyword' : '';
  }
  const next = source[start + word.length];
  if (next === ':') return 'property';
  if (KEYWORDS.has(word) || KEYWORDS.has(word.toLowerCase())) return 'keyword';
  return next === '(' ? 'function' : '';
}

/** 给代码加上着色用的 span（`tok-*`）；认不出的语言只转义。返回的 HTML 只含转义后的原文和固定的 span。 */
export function highlightCode(source: string, language: string) {
  const name = language.toLowerCase();
  const style = COMMENT_STYLES[name];
  if (!style) return escapeHtml(source);
  const shell = SHELL_LANGUAGES.has(name);
  let html = '';
  let last = 0;
  for (const match of source.matchAll(tokenPattern(style))) {
    const text = match[0];
    const { comment, flag, number, string, word } = match.groups ?? {};
    let kind = '';
    if (comment) kind = 'comment';
    else if (string) {
      kind = source[match.index + text.length] === ':' ? 'property' : 'string';
    } else if (flag) kind = shell ? 'property' : '';
    else if (number) kind = 'number';
    else if (word) kind = wordClass(source, match.index, text, shell);
    html += escapeHtml(source.slice(last, match.index));
    html += kind
      ? `<span class="tok-${kind}">${escapeHtml(text)}</span>`
      : escapeHtml(text);
    last = match.index + text.length;
  }
  return html + escapeHtml(source.slice(last));
}
