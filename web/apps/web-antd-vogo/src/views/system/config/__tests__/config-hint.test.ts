import { describe, expect, it, vi } from 'vitest';

import { configHint } from '../config-labels';

// 说明的分隔符随界面语言变化。
const locale = vi.hoisted(() => ({ separator: '；' }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) => {
    if (key === 'system.texts.configHintSeparator') return locale.separator;
    return params ? `${key}:${Object.values(params).join(',')}` : key;
  },
}));

const base = {
  defaultValue: '',
  key: 'x',
  kind: 'string' as const,
  limit: '' as const,
  locked: false,
  max: 0,
  min: 0,
  options: [] as { label: string; value: string }[],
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

  it('joins the parts with the separator of the current language', () => {
    locale.separator = '; ';
    try {
      expect(
        configHint({
          ...base,
          defaultValue: '5',
          kind: 'number',
          max: 100,
          min: 0,
          remark: '0 means no lock',
        }),
      ).toBe('0 means no lock; system.texts.configDefault:5; system.texts.configRange:0,100');
    } finally {
      locale.separator = '；';
    }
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
        kind: 'select',
        options: [
          { label: '10 秒', value: '10' },
          { label: '30 秒', value: '30' },
        ],
      }),
    ).toBe('system.texts.configDefault:10 秒');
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

  it('explains brand settings locked by the package', () => {
    expect(
      configHint({
        ...base,
        key: 'upload.antivirus.enabled',
        locked: true,
        remark: '生产环境必须扫描',
      }),
    ).toBe('生产环境必须扫描');
    expect(configHint({ ...base, locked: true })).toBe('system.texts.configLockedByPackage');
  });
});
