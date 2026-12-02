import type { LockScreenPlayMode } from './types';

/** 生成一轮播放顺序：random 打乱（避免新一轮第一张与上一张相同），其余按原顺序。 */
export function playOrder(
  count: number,
  playMode: LockScreenPlayMode | undefined,
  previous?: number,
  random: () => number = Math.random,
): number[] {
  const order = Array.from({ length: count }, (_, index) => index);
  if (playMode !== 'random' || count < 2) return order;
  for (let index = count - 1; index > 0; index -= 1) {
    const swap = Math.floor(random() * (index + 1));
    [order[index], order[swap]] = [order[swap]!, order[index]!];
  }
  if (order[0] === previous) {
    [order[0], order[1]] = [order[1]!, order[0]!];
  }
  return order;
}
