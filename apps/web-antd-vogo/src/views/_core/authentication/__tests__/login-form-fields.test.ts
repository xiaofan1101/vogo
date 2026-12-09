import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('login form field guidance', () => {
  it('uses domain tenant resolution and only asks for manual login inputs', () => {
    const source = readSource('../login.vue');

    expect(source).toContain('@submit="handleLogin"');
    expect(source).toContain('tenantId: detectedTenantId.value');
    expect(source).toContain('config.rememberAccountEnabled !== false');
    expect(source).toContain(':show-remember-me="rememberAccountEnabled"');
    expect(source).toContain(':show-code-login="false"');
    expect(source).toContain(':show-forget-password="providerId === \'local\'"');
    expect(source).toContain(':show-qrcode-login="false"');
    expect(source).toContain(':show-register="false"');
    expect(source).toContain(':show-third-party-login="false"');
    expect(source).toContain("placeholder: $t('core.login.accountPlaceholder')");
    expect(source).toContain("placeholder: $t('core.login.passwordPlaceholder')");
    expect(source).toContain('applyTenantBrand(config)');
    expect(source).toContain(':title="systemName"');
  });

  it('remembers only the account and never persists the password', () => {
    const source = readSource(
      '../../../../../../../packages/effects/common-ui/src/ui/authentication/login.vue',
    );

    expect(source).toContain('props.showRememberMe && rememberMe.value');
    expect(source).not.toMatch(/localStorage\.setItem\([^\n]*password/i);
    expect(source).not.toMatch(/formApi\.setFieldValue\(["']password["']/);
    expect(source).toContain(':aria-label="$t(\'authentication.rememberMe\')"');
  });
});
