import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

function authenticationStyle(): string {
  const source = readSource(
    '../../../../../packages/effects/layouts/src/authentication/authentication.vue',
  );
  return source.slice(source.indexOf('<style'));
}

function autofillRules(css: string): string[] {
  return [...css.matchAll(/[^{}]*autofill[^{}]*\{([^}]*)\}/g)].map((match) => match[1] ?? '');
}

describe('login page autofill styles', () => {
  // 浏览器自动填充过的输入框，切换深浅色后底色要立即跟着变。极长的背景过渡（例如 600000s）会把切换主题时的背景变化
  // 也拖成几天，输入框停在原来的颜色；改用主题背景色的内阴影盖住自动填充的底色，获得焦点时保留 1px 边线。
  it('covers the autofill tint with the theme background instead of a long transition', () => {
    const rules = autofillRules(authenticationStyle());
    expect(rules.length).toBeGreaterThan(0);
    for (const rule of rules) {
      expect(rule).not.toMatch(/transition[^;]*background-color/);
      expect(rule).toContain('inset 0 0 0 1000px hsl(var(--background))');
    }
    expect(rules.some((rule) => rule.includes('inset 0 0 0 1px hsl(var(--ring))'))).toBe(true);
  });
});
