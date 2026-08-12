import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

describe('system config notice layout', () => {
  it('keeps the notice title and explanation in one message line', () => {
    const source = readFileSync(
      fileURLToPath(new URL('../system/config/index.vue', import.meta.url)),
      'utf8',
    );

    expect(source).toContain(
      'message="使用须知：系统配置会影响平台运行行为，保存前请确认配置项含义；部分配置需要相关业务链路刷新后生效。"',
    );
    expect(source).not.toContain('<template #message>使用须知</template>');
  });
});
