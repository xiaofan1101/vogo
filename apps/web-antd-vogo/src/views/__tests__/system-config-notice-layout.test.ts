import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

describe('system config notice layout', () => {
  it('keeps the notice title and explanation in one message line', () => {
    const source = readFileSync(
      join(process.cwd(), 'apps/web-antd-vogo/src/views/system/config/index.vue'),
      'utf8',
    );

    const notice = source.match(/<a-alert\b[\s\S]*?\/>/)?.[0];
    expect(notice).toBeDefined();
    expect(notice).toContain(':message=');
    expect(notice).toContain(
      'system.texts.systemConfigurationAffectsPlatformBehaviorConfirmEachSettingBeforeSaving',
    );
    expect(notice).not.toContain(':description=');
    expect(notice).not.toContain('<template #message>');
  });
});
