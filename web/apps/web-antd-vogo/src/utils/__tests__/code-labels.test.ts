import { describe, expect, it, vi } from 'vitest';

import catalog from '../../../../../../server/internal/library/listfilter/catalog.json';
import { smsProviders } from '../../api/notification-center';
import { balanceChangeOptions, pointsChangeOptions } from '../../views/member/change-types';
import { STORAGE_DRIVERS } from '../../views/system/storage-config/storage-drivers';
import {
  agentTypeLabel,
  alertChannelOptions,
  smsProviderLabel,
  storageDriverLabel,
} from '../code-labels';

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
  '../../locales/langs/*/{bot,notification-center,operations,system,task-center}.json',
  { eager: true, import: 'default' },
);
const recycleNames = import.meta.glob<Record<string, string>>(
  '../../../../../../server/internal/library/i18n/locales/*/{queue_ops,recycle}.json',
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

/** 后端一类代码的名称，去掉编码前缀。 */
function namesWithPrefix(names: Record<string, string>, prefix: string) {
  return Object.fromEntries(
    Object.entries(names)
      .filter(([key]) => key.startsWith(prefix))
      .map(([key, name]) => [key.slice(prefix.length), name]),
  );
}

function namesInExport(names: Record<string, string>, set: string) {
  return namesWithPrefix(names, `export_value.${set}.`);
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

  it('shows the same names as the recycle bin in all 16 languages', () => {
    for (const path of Object.keys(exportNames)) {
      const language = path.split('/').at(-2)!;
      state.messages = pageMessages(language);
      const names: Record<string, string> = {};
      for (const [file, content] of Object.entries(recycleNames))
        if (file.includes(`/${language}/`)) Object.assign(names, content);
      const { options } = state.messages['task-center'] as {
        options: Record<'dependency' | 'route', Record<string, string>>;
      };
      // 「继承节点配置」只用于任务，回收站里的节点配置没有这个取值。
      const { inherit: _inherit, ...configurationRoutes } = options.route;

      expect(namesWithPrefix(names, 'recycle.route_strategy_'), language).toEqual(
        configurationRoutes,
      );
      expect(namesWithPrefix(names, 'recycle.dependency_condition_'), language).toEqual(
        options.dependency,
      );
      expect(namesWithPrefix(names, 'recycle.agent_type_'), language).toEqual({
        task: agentTypeLabel('task'),
      });
      expect(namesWithPrefix(names, 'queue_ops.channel_'), language).toEqual(
        namesOnPage(alertChannelOptions()),
      );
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
