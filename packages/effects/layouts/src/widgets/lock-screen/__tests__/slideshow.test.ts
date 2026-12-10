import { describe, expect, it } from 'vitest';

import { playOrder } from '../slideshow';

describe('lock screen play order', () => {
  it('keeps the gallery order for sequential and fixed playback', () => {
    expect(playOrder(4, 'sequential')).toEqual([0, 1, 2, 3]);
    expect(playOrder(3, 'fixed')).toEqual([0, 1, 2]);
  });

  it('shuffles every image once and never repeats the previous image first', () => {
    const order = playOrder(5, 'random', 4, () => 0.999);

    expect(order.toSorted((a, b) => a - b)).toEqual([0, 1, 2, 3, 4]);
    expect(order[0]).not.toBe(4);
  });
});
