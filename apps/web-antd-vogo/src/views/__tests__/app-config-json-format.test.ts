import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

import {
  formatJsonConfigValue,
  validateJsonConfigValue,
} from '../system/app-config/components/json-value';

describe('application config JSON editing', () => {
  it('formats valid JSON with two-space indentation', () => {
    expect(formatJsonConfigValue('{"enabled":true,"items":[1,2]}')).toBe(`{
  "enabled": true,
  "items": [
    1,
    2
  ]
}`);
  });

  it('reports invalid and empty JSON without changing it', () => {
    expect(validateJsonConfigValue('{"enabled":true}')).toBeUndefined();
    expect(validateJsonConfigValue('{enabled:true}')).toMatch(/^JSON 格式错误：/);
    expect(validateJsonConfigValue('   ')).toBe('JSON 内容不能为空');
    expect(() => formatJsonConfigValue('{enabled:true}')).toThrow();
  });

  it('only exposes formatting and validation controls for JSON values', () => {
    const source = readFileSync(
      fileURLToPath(
        new URL('../system/app-config/components/app-config-table.vue', import.meta.url),
      ),
      'utf8',
    );

    expect(source).toContain("editForm.valueType === 'json'");
    expect(source).toContain('格式化 JSON');
    expect(source).toContain('handleFormatJson');
    expect(source).toContain('validateJsonConfigValue(editForm.configValue)');
    expect(source.indexOf('label="值类型"')).toBeLessThan(source.indexOf('label="配置值"'));
    expect(source).not.toContain('lucide:braces');
  });
});
