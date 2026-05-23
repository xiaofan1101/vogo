import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), "utf8");
}

describe("login form field guidance", () => {
  it("uses domain tenant resolution and only asks for manual login inputs", () => {
    const source = readSource("../_core/authentication/login.vue");

    expect(source).toContain('@submit="handleLogin"');
    expect(source).toContain("tenantId: detectedTenantId.value");
    expect(source).toContain("config.loginCaptchaEnabled !== false");
    expect(source).toContain("config.rememberAccountEnabled !== false");
    expect(source).toContain(':show-remember-me="rememberAccountEnabled"');
    expect(source).toContain('placeholder: "请输入管理员账号"');
    expect(source).toContain('placeholder: "请输入登录密码"');
    expect(source).not.toContain("MOCK_USER_OPTIONS");
    expect(source).not.toContain("selectAccount");
    expect(source).not.toContain('fieldName: "tenantId"');
    expect(source).not.toContain(":show-field-label");
    expect(source).not.toContain("show-remember-password");
  });

  it("saves password together with remembered account without a separate remember password control", () => {
    const source = readSource(
      "../../../../../packages/effects/common-ui/src/ui/authentication/login.vue",
    );

    expect(source).toContain("REMEMBER_ME_PASSWORD_");
    expect(source).toContain("props.showRememberMe && rememberMe.value");
    expect(source).toMatch(/shouldRemember \? values\?\.password : ["']{2}/);
    expect(source).toMatch(/formApi\.setFieldValue\(["']password["'], localPassword\)/);
    expect(source).not.toContain("showRememberPassword");
    expect(source).not.toContain("rememberPassword");
    expect(source).not.toContain("$t('authentication.rememberPassword')");
  });
});
