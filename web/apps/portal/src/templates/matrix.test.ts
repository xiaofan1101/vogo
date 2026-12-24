import { expect, it } from 'vitest';

import { matrixColumns } from './matrix';

it.each([
  [1, 1],
  [2, 2],
  [3, 3],
  [4, 4],
  [5, 3],
  [6, 3],
  [7, 3],
  [8, 4],
  [12, 4],
])('arranges %i items in %i columns', (count, columns) => {
  expect(matrixColumns(count)).toBe(columns);
});
