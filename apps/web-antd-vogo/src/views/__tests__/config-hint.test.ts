import { describe, expect, it, vi } from 'vitest';

import { configHint, configOptionLabel } from '../system/config/config-labels';

vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${Object.values(params).join(',')}` : key,
  $te: (key: string) => key !== 'system.logModules.new-group',
}));

const base = {
  defaultValue: '',
  key: 'x',
  kind: 'string' as const,
  limit: '' as const,
  locked: false,
  max: 0,
  min: 0,
  options: [],
  platformValue: '',
  remark: '',
};

describe('config hints', () => {
  it('explains each setting with its remark, default value and allowed range', () => {
    expect(
      configHint({
        ...base,
        defaultValue: '5',
        kind: 'number',
        max: 100,
        min: 0,
        remark: '0 表示不锁定',
      }),
    ).toBe('0 表示不锁定；system.texts.configDefault:5；system.texts.configRange:0,100');
    expect(configHint({ ...base, defaultValue: 'true', kind: 'boolean' })).toBe(
      'system.texts.configDefault:system.texts.yes',
    );
    expect(configHint({ ...base, remark: '留空表示不限制' })).toBe('留空表示不限制');
  });

  it('shows a number default as the number, not as a same-valued option label', () => {
    // 10、30 也是锁屏轮播间隔的选项值（显示为「10 秒」），数字配置的默认值不能套用它们。
    expect(configHint({ ...base, defaultValue: '30', kind: 'number', max: 365, min: 1 })).toBe(
      'system.texts.configDefault:30；system.texts.configRange:1,365',
    );
    expect(
      configHint({
        ...base,
        defaultValue: '10',
        key: 'lockScreen.intervalSeconds',
        kind: 'select',
      }),
    ).toBe('system.texts.configDefault:system.texts.lockScreenInterval10');
  });

  it('states what the platform requires of the tenant', () => {
    expect(
      configHint({ ...base, kind: 'number', limit: 'max', max: 100, min: 1, platformValue: '100' }),
    ).toBe('system.texts.configRange:1,100；system.texts.configPlatformMax:100');
    expect(
      configHint({ ...base, kind: 'number', limit: 'min', max: 64, min: 10, platformValue: '10' }),
    ).toBe('system.texts.configRange:10,64；system.texts.configPlatformMin:10');
    expect(configHint({ ...base, kind: 'boolean', limit: 'min', platformValue: 'true' })).toBe(
      'system.texts.configPlatformRequired',
    );
    expect(
      configHint({ ...base, kind: 'textarea', limit: 'subset', platformValue: '.jpg,.png' }),
    ).toBe('system.texts.configPlatformExtensions:.jpg,.png');
  });

  it('does not repeat the whole Markdown template as the default value', () => {
    expect(
      configHint({
        ...base,
        defaultValue: '## 一、适用范围\n很长的协议模板',
        kind: 'markdown',
        remark: '默认文本是通用模板，上线前请由法务审核修改。',
      }),
    ).toBe('默认文本是通用模板，上线前请由法务审核修改。');
  });

  it('does not list the default choices of a checklist in the hint', () => {
    expect(
      configHint({
        ...base,
        defaultValue: 'auth,user,role',
        kind: 'multi-select',
        remark: '勾选的模块记录查看操作',
      }),
    ).toBe('勾选的模块记录查看操作');
  });

  it('names operation log modules and falls back to the route name for new ones', () => {
    expect(configOptionLabel('sys.log.module', 'dict-type')).toBe('system.logModules.dict-type');
    expect(configOptionLabel('sys.log.module', 'new-group')).toBe('new-group');
  });

  it('explains brand settings locked by the package', () => {
    expect(configHint({ ...base, locked: true })).toBe('system.texts.configLockedByPackage');
  });
});

// 后台登录图形验证码的三个选项按配置项单独显示名称，不和其他下拉配置的同名取值混用。
describe('admin login captcha options', () => {
  it('names each mode', () => {
    expect(configOptionLabel('security.login.captchaMode', 'off')).toBe(
      'system.texts.loginCaptchaOff',
    );
    expect(configOptionLabel('security.login.captchaMode', 'failures')).toBe(
      'system.texts.loginCaptchaAfterFailures',
    );
    expect(configOptionLabel('security.login.captchaMode', 'always')).toBe(
      'system.texts.loginCaptchaAlways',
    );
  });
});
