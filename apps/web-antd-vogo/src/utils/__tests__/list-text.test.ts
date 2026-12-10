import { describe, expect, it, vi } from 'vitest';

import enCore from '../../locales/langs/en-US/core.json';
import zhCore from '../../locales/langs/zh-CN/core.json';

const catalogs: Record<string, typeof zhCore> = { 'en-US': enCore, 'zh-CN': zhCore };
let locale = 'zh-CN';

// 按当前语言取 core 语言包里的文案，并代入 {参数}。
vi.mock('#/locales', () => ({
  $t: (key: string, params: Record<string, unknown> = {}) => {
    let node: unknown = catalogs[locale];
    for (const part of key.replace(/^core\./, '').split('.')) {
      node = (node as Record<string, unknown> | undefined)?.[part];
    }
    const message = typeof node === 'string' ? node : key;
    return message.replaceAll(/\{(\w+)\}/g, (_, name: string) => String(params[name]));
  },
}));

const { joinList, labelText, labelValue, withNote } = await import('../list-text');

describe('joinList', () => {
  it('joins items with the separator of the interface language', () => {
    locale = 'zh-CN';
    expect(joinList(['甲', '乙'])).toBe('甲、乙');
    locale = 'en-US';
    expect(joinList(['Sales', 'Support'])).toBe('Sales, Support');
    expect(joinList([])).toBe('');
  });
});

describe('label and note text', () => {
  it('uses Chinese punctuation only in the Chinese interface', () => {
    locale = 'zh-CN';
    expect(labelText('下次执行')).toBe('下次执行：');
    expect(labelValue('负责人', '张三')).toBe('负责人：张三');
    expect(withNote('王五', 'wangwu')).toBe('王五（wangwu）');
    locale = 'en-US';
    expect(labelText('Next runs')).toBe('Next runs:');
    expect(labelValue('Leader', 'Alice')).toBe('Leader: Alice');
    expect(withNote('Alice', 'alice')).toBe('Alice (alice)');
  });
});
