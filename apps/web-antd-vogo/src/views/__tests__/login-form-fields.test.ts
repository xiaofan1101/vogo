import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('login form field guidance', () => {
  it('uses domain tenant resolution and only asks for manual login inputs', () => {
    const source = readSource('../_core/authentication/login.vue');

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
    expect(source).toContain('localizeSystemName(systemName.value)');
    expect(source).toContain('applyTenantBrand(config)');
    expect(readSource('../../composables/use-tenant-brand.ts')).toContain(
      "$t('core.login.defaultSystemName')",
    );
    expect(source).toContain(':title="localizedSystemName"');
    expect(source).not.toContain('MOCK_USER_OPTIONS');
    expect(source).not.toContain('selectAccount');
    expect(source).not.toContain('fieldName: "tenantId"');
    expect(source).not.toContain(':show-field-label');
    expect(source).not.toContain('show-remember-password');
    expect(source).not.toContain('SliderCaptcha');
    expect(source).not.toContain('loginCaptchaEnabled');
  });

  it('remembers only the account and never persists the password', () => {
    const source = readSource(
      '../../../../../packages/effects/common-ui/src/ui/authentication/login.vue',
    );

    expect(source).toContain('props.showRememberMe && rememberMe.value');
    expect(source).not.toContain('REMEMBER_ME_PASSWORD_');
    expect(source).not.toMatch(/localStorage\.setItem\([^\n]*password/i);
    expect(source).not.toMatch(/formApi\.setFieldValue\(["']password["']/);
    expect(source).not.toContain('showRememberPassword');
    expect(source).not.toContain('rememberPassword');
    expect(source).not.toContain("$t('authentication.rememberPassword')");
    expect(source).toContain(':aria-label="$t(\'authentication.rememberMe\')"');
  });
});
