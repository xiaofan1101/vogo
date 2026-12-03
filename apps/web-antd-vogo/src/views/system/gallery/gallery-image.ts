import type { GalleryApi } from '#/api/system/gallery';

import { $t } from '#/locales';

/** 平台租户：它的图片就是所有租户可见的平台内置图片。 */
export const PLATFORM_TENANT_ID = 'default';

export const GALLERY_STATUS_ENABLED = 1;
export const GALLERY_STATUS_DISABLED = 2;

/** 以下限制与服务端一致：上限按动图需要放宽到 50 MB；锁屏会整张加载，越大的图片锁屏出现得越慢。 */
export const GALLERY_IMAGE_MAX_MB = 50;
export const GALLERY_IMAGE_EXTENSIONS: readonly string[] = [
  '.jpg',
  '.jpeg',
  '.png',
  '.webp',
  '.gif',
];
export const GALLERY_IMAGE_ACCEPT = GALLERY_IMAGE_EXTENSIONS.join(',');
export const GALLERY_NAME_MAX_LENGTH = 64;
export const GALLERY_SORT_MAX = 9999;

const BYTES_PER_MB = 1024 * 1024;
/** 临时地址到期前留出的余量（秒），给加载图片留时间。 */
const URL_EXPIRY_MARGIN_SECONDS = 30;

export type GalleryUploadProblem = 'extension' | 'tooLarge';

function splitExtension(fileName: string): { base: string; ext: string } {
  const dot = fileName.lastIndexOf('.');
  if (dot === -1) return { base: fileName, ext: '' };
  return { base: fileName.slice(0, dot), ext: fileName.slice(dot).toLowerCase() };
}

/** 上传前按服务端规则预检后缀和大小；通过时返回 undefined。 */
export function galleryUploadProblem(file: {
  name: string;
  size: number;
}): GalleryUploadProblem | undefined {
  if (!GALLERY_IMAGE_EXTENSIONS.includes(splitExtension(file.name).ext)) return 'extension';
  if (file.size > GALLERY_IMAGE_MAX_MB * BYTES_PER_MB) return 'tooLarge';
  return undefined;
}

/** 用去掉后缀的文件名作为默认图片名称，按字符截到名称上限。 */
export function galleryNameFromFile(fileName: string): string {
  const base = splitExtension(fileName).base.trim();
  return [...base].slice(0, GALLERY_NAME_MAX_LENGTH).join('').trim();
}

/** 列表里最早到期的临时地址即将失效时返回 true，此时应重新加载列表换取新地址。 */
export function isGalleryListStale(
  items: ReadonlyArray<Pick<GalleryApi.Item, 'expiresAt'>>,
  nowMs: number,
): boolean {
  const expiries = items.map((item) => item.expiresAt).filter((expiresAt) => expiresAt > 0);
  if (expiries.length === 0) return false;
  return nowMs / 1000 >= Math.min(...expiries) - URL_EXPIRY_MARGIN_SECONDS;
}

export function galleryStatusOptions(): { label: string; value: number }[] {
  return [
    { label: $t('gallery.enabled'), value: GALLERY_STATUS_ENABLED },
    { label: $t('gallery.disabled'), value: GALLERY_STATUS_DISABLED },
  ];
}
