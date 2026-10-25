import { describe, expect, it } from 'vitest';

import { DICT_TYPE_CODE_PATTERN } from '../system/dict/dict-type-code';

describe('dictionary type code', () => {
  it('accepts the same codes as the server', () => {
    for (const code of ['sys_user_gender', 'a', 'order_status_2']) {
      expect(DICT_TYPE_CODE_PATTERN.test(code), code).toBe(true);
    }
    for (const code of ['Bad Type', '1abc', 'sys-user', '字典', `a${'b'.repeat(64)}`]) {
      expect(DICT_TYPE_CODE_PATTERN.test(code), code).toBe(false);
    }
  });
});
