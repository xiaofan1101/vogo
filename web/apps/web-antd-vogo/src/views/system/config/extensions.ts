/** 允许文件后缀：配置值是逗号分隔的后缀（如 .pdf,.docx），页面按标签录入。规则与服务端 extensionPattern 一致。 */

// 点加 1 到 16 个小写字母或数字；上传时只比较文件名最后一个点之后的部分，.tar.gz 这类多段后缀不生效。
const EXTENSION_PATTERN = /^\.[a-z\d]{1,16}$/;

/** 一个后缀规范成小写、以点开头的写法，如 PDF → .pdf。 */
function normalizeExtension(value: string): string {
  const extension = value.trim().toLowerCase();
  return extension && !extension.startsWith('.') ? `.${extension}` : extension;
}

/** 配置值拆成后缀列表，规范写法、去掉空项和重复。 */
export function splitExtensions(value: string): string[] {
  return normalizeExtensions(value.split(',')).valid;
}

/** 规范输入的标签：有效的去重后保留，无效的（含多段后缀、空格、符号）单独列出，便于提示。 */
export function normalizeExtensions(values: string[]): { invalid: string[]; valid: string[] } {
  const valid: string[] = [];
  const invalid: string[] = [];
  for (const value of values) {
    const extension = normalizeExtension(value);
    if (!extension) continue;
    if (!EXTENSION_PATTERN.test(extension)) {
      invalid.push(value.trim());
    } else if (!valid.includes(extension)) {
      valid.push(extension);
    }
  }
  return { invalid, valid };
}
