import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

describe('system config notice layout', () => {
  it('keeps the notice title and explanation in one message line', () => {
    const source = readFileSync(
      join(process.cwd(), 'apps/web-antd-vogo/src/views/system/config/index.vue'),
      'utf8',
    );

    expect(source).toContain(
      "$t('system.texts.systemConfigurationAffectsPlatformBehaviorConfirmEachSettingBeforeSaving')",
    );
    const noticeStart = source.indexOf('<a-alert\n      class="mb-3"');
    const panelStart = source.indexOf('<div class="system-config-panel">');
    expect(noticeStart).toBeGreaterThan(-1);
    expect(source.slice(noticeStart, panelStart)).not.toContain('<template #message>');
  });
});
