/** 动态码是 6 位数字。 */
export const MFA_CODE_PATTERN = /^\d{6}$/;

export interface RecoveryCodesTextLabels {
  account: string;
  createdAt: string;
  note: string;
  title: string;
}

/** 恢复码下载文件的内容：标题、账号、生成时间、说明，之后每行一个恢复码。 */
export function buildRecoveryCodesText(
  codes: readonly string[],
  labels: RecoveryCodesTextLabels,
): string {
  return [labels.title, labels.account, labels.createdAt, labels.note, '', ...codes, ''].join('\n');
}

/** 把文本保存成浏览器下载的 txt 文件；内容只在本机生成，不经过服务端。 */
export function downloadTextFile(filename: string, content: string): void {
  const url = URL.createObjectURL(new Blob([content], { type: 'text/plain;charset=utf-8' }));
  const link = document.createElement('a');
  link.href = url;
  link.download = filename;
  link.rel = 'noopener';
  document.body.append(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}

/** 密钥每 4 个字符一组显示，便于手动输入；复制时用原始密钥。 */
export function groupSecret(secret: string): string {
  return secret.match(/.{1,4}/g)?.join(' ') ?? '';
}
