import { describe, expect, it, vi } from 'vitest';

import catalog from '../../../../../../server/internal/library/listfilter/catalog.json';
import { smsProviders } from '../../api/notification-center';
import { balanceChangeOptions, pointsChangeOptions } from '../../views/member/change-types';
import { STORAGE_DRIVERS } from '../../views/system/storage-config/storage-drivers';
import { smsProviderLabel, storageDriverLabel } from '../code-labels';

type Messages = Record<string, unknown>;

const state = vi.hoisted(() => ({ messages: {} as Record<string, unknown> }));
vi.mock('#/locales', () => ({
  $t: (key: string) => {
    let value: unknown = state.messages;
    for (const part of key.split('.')) value = (value as Messages | undefined)?.[part];
    return value;
  },
}));
vi.mock('#/api/request', () => ({ requestClient: {} }));

const pageTexts = import.meta.glob<Messages>(
  '../../locales/langs/*/{notification-center,operations,system}.json',
  { eager: true, import: 'default' },
);
const exportNames = import.meta.glob<Record<string, string>>(
  '../../../../../../server/internal/library/i18n/locales/*/export_value.json',
  { eager: true, import: 'default' },
);

function pageMessages(language: string): Messages {
  return Object.fromEntries(
    Object.entries(pageTexts)
      .filter(([path]) => path.includes(`/${language}/`))
      .map(([path, content]) => [path.split('/').pop()!.replace('.json', ''), content]),
  );
}

/** 后台导出文件里一类代码的名称，去掉编码前缀。 */
function namesInExport(names: Record<string, string>, set: string) {
  const prefix = `export_value.${set}.`;
  return Object.fromEntries(
    Object.entries(names)
      .filter(([key]) => key.startsWith(prefix))
      .map(([key, name]) => [key.slice(prefix.length), name]),
  );
}

function namesOnPage(options: { label: string; value: string }[]) {
  return Object.fromEntries(options.map(({ label, value }) => [value, label]));
}

describe('code labels', () => {
  it('shows the same names as the exported files in all 16 languages', () => {
    const languages = Object.entries(exportNames);
    expect(languages).toHaveLength(16);

    for (const [path, names] of languages) {
      const language = path.split('/').at(-2)!;
      state.messages = pageMessages(language);

      expect(namesOnPage(balanceChangeOptions()), language).toEqual(
        namesInExport(names, 'balance_change'),
      );
      expect(namesOnPage(pointsChangeOptions()), language).toEqual(
        namesInExport(names, 'points_change'),
      );
      expect(
        namesOnPage(smsProviders.map((value) => ({ label: smsProviderLabel(value), value }))),
        language,
      ).toEqual(namesInExport(names, 'sms_provider'));
      expect(
        namesOnPage(STORAGE_DRIVERS.map((value) => ({ label: storageDriverLabel(value), value }))),
        language,
      ).toEqual(namesInExport(names, 'storage_driver'));
    }
  });

  it('keeps a code without a registered name as it is', () => {
    expect(smsProviderLabel('legacy')).toBe('legacy');
  });

  it('offers every provider and storage driver as a list filter choice', () => {
    const choices = (resource: 'smsLog' | 'tenantBackup', key: string) =>
      catalog[resource].fields.find((field) => field.key === key);

    expect(choices('smsLog', 'provider')).toMatchObject({ choices: [...smsProviders] });
    expect(choices('tenantBackup', 'driver')).toMatchObject({ choices: STORAGE_DRIVERS });
  });
});
