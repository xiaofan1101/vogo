import { afterEach, describe, expect, it } from 'vitest';

import { randomUUID } from '../random-uuid';

const UUID_V4 = /^[\da-f]{8}-[\da-f]{4}-4[\da-f]{3}-[89ab][\da-f]{3}-[\da-f]{12}$/;
const original = Object.getOwnPropertyDescriptor(globalThis.crypto, 'randomUUID');

afterEach(() => {
  if (original) Object.defineProperty(globalThis.crypto, 'randomUUID', original);
  else delete (globalThis.crypto as { randomUUID?: unknown }).randomUUID;
});

describe('randomUUID', () => {
  it('still produces distinct version 4 UUIDs over plain HTTP where crypto.randomUUID is missing', () => {
    Object.defineProperty(globalThis.crypto, 'randomUUID', {
      configurable: true,
      value: undefined,
    });

    const first = randomUUID();
    const second = randomUUID();

    expect(first).toMatch(UUID_V4);
    expect(second).toMatch(UUID_V4);
    expect(first).not.toBe(second);
  });
});
