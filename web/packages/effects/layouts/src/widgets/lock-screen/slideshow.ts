import type { LockScreenPlayMode } from './types';

/** 交换数组里两个位置的元素；调用方保证下标都在范围内。 */
function swapItems(items: number[], first: number, second: number) {
  const value = items[first];
  const other = items[second];
  if (value === undefined || other === undefined) return;
  items[first] = other;
  items[second] = value;
}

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
    swapItems(order, index, Math.floor(random() * (index + 1)));
  }
  if (order[0] === previous) swapItems(order, 0, 1);
  return order;
}
