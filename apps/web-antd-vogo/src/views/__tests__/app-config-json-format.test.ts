import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

import {
  formatJsonConfigValue,
  validateJsonConfigValue,
} from '../system/app-config/components/json-value';

describe('application config JSON editing', () => {
  const translate = (key: string, params: Record<string, unknown> = {}) => {
    const messages: Record<string, string> = {
      'system.texts.jsonContentCannotBeEmpty': 'JSON 内容不能为空',
      'system.texts.jsonFormatErrorArg0': 'JSON 格式错误：{arg0}',
      'system.texts.unableToParseJsonContent': '无法解析 JSON 内容',
    };
    return (messages[key] ?? key).replace(/\{(\w+)\}/g, (_, name) => String(params[name] ?? ''));
  };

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
    expect(validateJsonConfigValue('{"enabled":true}', translate)).toBeUndefined();
    expect(validateJsonConfigValue('{enabled:true}', translate)).toMatch(/^JSON 格式错误：/);
    expect(validateJsonConfigValue('   ', translate)).toBe('JSON 内容不能为空');
    expect(() => formatJsonConfigValue('{enabled:true}', translate)).toThrow();
  });

  it('only exposes formatting and validation controls for JSON values', () => {
    const source = readFileSync(
      join(
        process.cwd(),
        'apps/web-antd-vogo/src/views/system/app-config/components/app-config-table.vue',
      ),
      'utf8',
    );

    expect(source).toContain("editForm.valueType === 'json'");
    expect(source).toContain("$t('system.texts.formatJson')");
    expect(source).toContain('handleFormatJson');
    expect(source).toContain('validateJsonConfigValue(editForm.configValue)');
    expect(source.lastIndexOf("$t('system.texts.valueType')")).toBeLessThan(
      source.lastIndexOf("$t('system.texts.configurationValue')"),
    );
    expect(source).not.toContain('lucide:braces');
  });
});
