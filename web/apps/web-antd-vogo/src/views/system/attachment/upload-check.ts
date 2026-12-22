/** 上传前预检使用的服务端限制；allowedExt 为空表示不限后缀。 */
export interface UploadLimits {
  allowedExt: string[];
  maxSizeMb: number;
}

export type UploadProblem = 'extension' | 'tooLarge';

const MB = 1024 * 1024;

/** 与服务端相同的大小和后缀规则；通过时返回 undefined。 */
export function uploadProblem(
  file: { name: string; size: number },
  limits: UploadLimits,
): undefined | UploadProblem {
  if (limits.maxSizeMb > 0 && file.size > limits.maxSizeMb * MB) return 'tooLarge';
  if (limits.allowedExt.length === 0) return undefined;
  const dot = file.name.lastIndexOf('.');
  const ext = dot === -1 ? '' : file.name.slice(dot).toLowerCase();
  return ext && limits.allowedExt.includes(ext) ? undefined : 'extension';
}
