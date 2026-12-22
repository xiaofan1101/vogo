export interface FileNameParts {
  ext: string;
  stem: string;
}

/** 拆出后缀（含点）；只改名称部分，后缀保持不变。与后端一致，以点开头的名称整体是后缀。 */
export function splitFileName(name: string): FileNameParts {
  const index = name.lastIndexOf('.');
  if (index === -1) return { ext: '', stem: name };
  return { ext: name.slice(index), stem: name.slice(0, index) };
}

/** 生成新文件名；名称为空或包含目录分隔符时返回空字符串。 */
export function renamedFileName(stem: string, ext: string): string {
  const trimmed = stem.trim();
  if (!trimmed || /[/\\]/.test(trimmed)) return '';
  return `${trimmed}${ext}`;
}
