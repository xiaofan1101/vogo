import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

import { isValidAlertReceiver } from '../task-center/alerts/receiver-validation';

describe('alert receiver validation', () => {
  it('accepts positive bigint user IDs only for inbox alerts', () => {
    expect(isValidAlertReceiver('inbox', '9223372036854775807')).toBe(true);
    for (const value of ['0', '-1', 'abc', '1.5', '9223372036854775808', 'ops@example.com']) {
      expect(isValidAlertReceiver('inbox', value)).toBe(false);
    }
  });
  it('accepts email addresses only for the email channel', () => {
    expect(isValidAlertReceiver('email', 'ops@example.com')).toBe(true);
    expect(isValidAlertReceiver('email', 'https://example.com/hook')).toBe(false);
    expect(isValidAlertReceiver('email', 'ops@example')).toBe(false);
  });

  it('accepts absolute HTTPS URLs only for the webhook channel', () => {
    expect(isValidAlertReceiver('webhook', 'https://example.com/hooks/job')).toBe(true);
    expect(isValidAlertReceiver('webhook', 'http://example.com/hooks/job')).toBe(false);
    expect(isValidAlertReceiver('webhook', '/hooks/job')).toBe(false);
    expect(isValidAlertReceiver('webhook', 'ops@example.com')).toBe(false);
  });

  it('escapes email examples in vue-i18n messages', () => {
    for (const locale of ['zh-CN', 'en-US']) {
      const messages = JSON.parse(
        readFileSync(
          join(process.cwd(), `apps/web-antd-vogo/src/locales/langs/${locale}/task-center.json`),
          'utf8',
        ),
      );
      for (const message of [
        messages.alertRules.emailReceiverPlaceholder,
        messages.validation.alertEmailReceivers,
      ]) {
        expect(message).toContain("{'@'}");
        expect(message).not.toMatch(/[\w.+-]+@[\w.-]+/);
      }
    }
  });

  it('renders exactly one channel-specific receiver field', () => {
    const source = readFileSync(
      join(process.cwd(), 'apps/web-antd-vogo/src/views/task-center/alerts/rules-panel.vue'),
      'utf8',
    );
    expect(source).toContain(`v-if="selectedChannel === 'email'"`);
    expect(source).toContain('v-else');
  });
});
