export type LockScreenBackgroundMode = 'color' | 'gallery' | 'theme';
export type LockScreenPlayMode = 'fixed' | 'random' | 'sequential';

/** 锁屏背景图片；url 是图片地址，过期后由应用换成新地址，id 保持不变。 */
export interface LockScreenBackgroundImage {
  id: string;
  url: string;
}

/**
 * 锁屏背景。不传或 mode 为 theme 时用主题色渐变；color 用 color 代替主题色；
 * gallery 播放 images：fixed 只显示第一张，sequential 按顺序、random 随机，每 intervalSeconds 秒切换。
 */
export interface LockScreenBackground {
  mode: LockScreenBackgroundMode;
  color?: string;
  playMode?: LockScreenPlayMode;
  intervalSeconds?: number;
  images?: LockScreenBackgroundImage[];
}
