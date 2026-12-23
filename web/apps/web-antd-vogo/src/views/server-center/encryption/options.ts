import type { ServerCenterApi } from '#/api/server-center';
import type { EncryptionApi } from '#/api/server-center/encryption';

import { preferences } from '@vben/preferences';
import { formatDateTime } from '@vben/utils';

import { $t } from '#/locales';

/** 平台租户的编号：加密主密钥只有平台租户能看到和配置。 */
export const PLATFORM_TENANT_ID = 'default';
export const ENCRYPTION_LIST_CODE = 'server-center:encryption:list';
export const ENCRYPTION_MANAGE_CODE = 'server-center:encryption:manage';
/** 「Server中心 → 加密主密钥」页的路径，顶栏未配置提示的「去配置」跳到这里。 */
export const ENCRYPTION_PAGE_PATH = '/server-center/encryption';
/** 「Server中心 → Server节点」页：各节点持有哪些本地主密钥、把主密钥同步到缺少的节点。 */
export const SERVER_NODES_PATH = '/server-center/nodes';
export const SERVER_NODE_LIST_CODE = 'server-center:node:list';

export const KMS_PROVIDERS: readonly EncryptionApi.Provider[] = [
  'aws',
  'alibaba',
  'tencent',
  'huawei',
  'azure',
  'gcp',
];

/** 各服务商区域输入框的示例；Azure 填 Key Vault 地址，Google Cloud 的位置写在资源名里，不填区域。 */
export const REGION_EXAMPLES: Record<EncryptionApi.Provider, string> = {
  alibaba: 'cn-hangzhou',
  aws: 'us-east-1',
  azure: 'https://<vault-name>.vault.azure.net',
  gcp: '',
  huawei: 'cn-north-4',
  tencent: 'ap-guangzhou',
};

/**
 * 各服务商的官方 KMS 地址，供「专属或内网地址」下拉选择：按区域生成（AWS 的密钥编号填 ARN 时从 ARN 取区域，
 * Google Cloud 从密钥资源名取位置），没填区域时只列不依赖区域的地址。留空就用 SDK 默认的官方地址，也可以自己填。
 * Azure 访问的是 Key Vault 地址，不用这一项，返回空列表。
 */
export function officialKmsEndpoints(
  provider: string | undefined,
  region: string,
  keyId: string,
): string[] {
  const area = region.trim();
  switch (provider) {
    case 'alibaba': {
      return area
        ? [`https://kms.${area}.aliyuncs.com`, `https://kms-vpc.${area}.aliyuncs.com`]
        : [];
    }
    case 'aws': {
      return awsKmsEndpoints(awsArnRegion(keyId) || area);
    }
    case 'gcp': {
      const location = /^projects\/[^/]+\/locations\/([^/]+)\//.exec(keyId.trim())?.[1];
      return location && location !== 'global'
        ? ['https://cloudkms.googleapis.com', `https://${location}-cloudkms.googleapis.com`]
        : ['https://cloudkms.googleapis.com'];
    }
    case 'huawei': {
      return area ? [`https://kms.${area}.myhuaweicloud.com`] : [];
    }
    case 'tencent': {
      const regional = area ? [`https://kms.${area}.tencentcloudapi.com`] : [];
      return [
        'https://kms.tencentcloudapi.com',
        ...regional,
        'https://kms.internal.tencentcloudapi.com',
      ];
    }
    default: {
      return [];
    }
  }
}

/** ARN 形如 arn:aws:kms:us-east-1:123456789012:key/…，第 4 段是区域。 */
function awsArnRegion(keyId: string): string {
  const parts = keyId.trim().split(':');
  return parts[0] === 'arn' && parts.length > 3 ? (parts[3] ?? '') : '';
}

/** 中国区用 amazonaws.com.cn；美国和加拿大的区域另有 FIPS 地址。 */
function awsKmsEndpoints(region: string): string[] {
  if (!region) return [];
  if (region.startsWith('cn-')) return [`https://kms.${region}.amazonaws.com.cn`];
  const standard = `https://kms.${region}.amazonaws.com`;
  return /^(?:us|ca)-/.test(region)
    ? [standard, `https://kms-fips.${region}.amazonaws.com`]
    : [standard];
}

/** 数值设置的取值范围，和后端校验一致：复用和缓存最长 30 天；加密次数上限低于 AES-GCM 随机 nonce 的安全上限。 */
export const WINDOW_MIN_SECONDS = 60;
export const WINDOW_MAX_SECONDS = 30 * 24 * 60 * 60;
export const MAX_USES_LIMIT = 1_000_000_000;
export const MAX_ENTRIES_LIMIT = 1_000_000;

/** 重新加密任务运行中时刷新状态的间隔。 */
export const REWRAP_POLL_MS = 3000;

const SECONDS_PER_MINUTE = 60;
const SECONDS_PER_HOUR = 60 * SECONDS_PER_MINUTE;
const SECONDS_PER_DAY = 24 * SECONDS_PER_HOUR;

export function t(key: string, params?: Record<string, unknown>): string {
  return params
    ? $t(`server-center.encryption.${key}`, params)
    : $t(`server-center.encryption.${key}`);
}

/** 主密钥探测结果的颜色和文字，「加密主密钥」页和节点详情共用。 */
export const PROBE_COLORS: Record<EncryptionApi.NodeProbe['probeStatus'], string> = {
  expired: 'warning',
  fail: 'error',
  ok: 'success',
  pending: 'default',
  unconfigured: 'default',
};

export function probeText(
  probe: Pick<EncryptionApi.NodeProbe, 'probeCheck' | 'probeReason' | 'probeStatus'>,
): string {
  return probe.probeStatus === 'fail'
    ? t('probe.failed', {
        check: t(`probe.checks.${probe.probeCheck}`),
        reason: t(`probe.reasons.${probe.probeReason}`),
      })
    : t(`probe.${probe.probeStatus}`);
}

export function providerLabel(provider: string): string {
  return t(`providers.${provider}`);
}

/** 秒数换算成天、小时、分钟、秒，例如 86400 显示「1 天」，90 显示「1 分钟 30 秒」。 */
export function formatDuration(totalSeconds: null | number | undefined): string {
  const total = Math.max(0, Math.floor(totalSeconds ?? 0));
  const parts: [string, number][] = [
    ['days', Math.floor(total / SECONDS_PER_DAY)],
    ['hours', Math.floor((total % SECONDS_PER_DAY) / SECONDS_PER_HOUR)],
    ['minutes', Math.floor((total % SECONDS_PER_HOUR) / SECONDS_PER_MINUTE)],
    ['seconds', total % SECONDS_PER_MINUTE],
  ];
  const text = parts
    .filter(([, count]) => count > 0)
    .map(([unit, count]) => t(`units.${unit}`, { count }));
  return text.length > 0 ? text.join(' ') : t('units.seconds', { count: 0 });
}

/** 大数按界面语言简写，例如 100000000 中文显示「1亿」、英文显示「100M」。 */
export function formatCount(value: null | number | undefined): string {
  return new Intl.NumberFormat(preferences.app.locale, { notation: 'compact' }).format(value ?? 0);
}

/** 接口返回 UTC 时间，按账号时区显示；空值显示破折号。 */
export function formatTime(value: string): string {
  return value ? formatDateTime(value) : '—';
}

/** 一把主密钥的简要说明：KMS 是服务商、区域或地址、密钥编号；本地主密钥是指纹。 */
export function masterKeySummary(key: EncryptionApi.MasterKey): string {
  if (key.mode === 'local') return t('localKeySummary', { fingerprint: key.fingerprint });
  return [providerLabel(key.provider), key.region, key.keyId].filter(Boolean).join(' · ');
}

/** 本地主密钥在配置里的身份：当前、历史（还用来解开旧密文）、未启用（从没当过当前主密钥）。 */
export type LocalKeyRole = Exclude<ServerCenterApi.MasterKeyRole, 'unregistered'>;

/** 本地主密钥身份的名称，「Server中心」两个页面共用。 */
export function masterKeyRoleText(role: ServerCenterApi.MasterKeyRole): string {
  return $t(`server-center.masterKeyRoles.${role}`);
}

/** 各身份的标签颜色；未启用的不加颜色，未登记的用灰色。 */
export const MASTER_KEY_ROLE_COLORS: Record<ServerCenterApi.MasterKeyRole, string | undefined> = {
  current: 'blue',
  history: 'purple',
  unregistered: 'default',
  unused: undefined,
};

const LOCAL_KEY_ROLE_ORDER: Record<LocalKeyRole, number> = { current: 0, history: 2, unused: 1 };

export interface DescribedLocalKey extends EncryptionApi.LocalKey {
  role: LocalKeyRole;
}

type KeyConfig = Pick<EncryptionApi.Status, 'current' | 'history'>;

function localHistoryIndex(fingerprint: string, history: readonly EncryptionApi.MasterKey[]) {
  return history.findIndex((key) => key.mode === 'local' && key.fingerprint === fingerprint);
}

export function localKeyRole(fingerprint: string, config: KeyConfig): LocalKeyRole {
  if (config.current?.mode === 'local' && config.current.fingerprint === fingerprint) {
    return 'current';
  }
  return localHistoryIndex(fingerprint, config.history) === -1 ? 'unused' : 'history';
}

/**
 * 给本地主密钥标上身份并排序：当前在前，其次未启用（生成时间新的在前），最后历史（按「历史主密钥」表的顺序，
 * 最近换下的在前）。没有生成时间的排在同一身份的最后。
 */
export function describeLocalKeys(
  keys: readonly EncryptionApi.LocalKey[],
  config: KeyConfig,
): DescribedLocalKey[] {
  return keys
    .map((key) => ({ ...key, role: localKeyRole(key.fingerprint, config) }))
    .toSorted(
      (a, b) =>
        LOCAL_KEY_ROLE_ORDER[a.role] - LOCAL_KEY_ROLE_ORDER[b.role] ||
        localHistoryIndex(a.fingerprint, config.history) -
          localHistoryIndex(b.fingerprint, config.history) ||
        b.generatedAt.localeCompare(a.generatedAt) ||
        a.fingerprint.localeCompare(b.fingerprint),
    );
}

/** 本地主密钥的生成时间说明，例如「生成于 2026-12-07 08:21:59」；没有生成时间时说明未知。 */
export function localKeyGeneratedText(generatedAt: string): string {
  return generatedAt
    ? t('keyGeneratedAt', { time: formatTime(generatedAt) })
    : t('keyGeneratedAtUnknown');
}

/** 一次需要当前密码（开启了二次验证时再加动态码）确认的操作。 */
export interface VerifyRequest {
  title: string;
  /** 确认框里的说明 */
  notice: string;
  danger?: boolean;
  /** 签名密钥解不开时，在确认框里提供「重置签名密钥」选项 */
  allowSigningKeyReset?: boolean;
  submit: (verification: VerifyResult) => Promise<unknown>;
}

/** 确认框的结果：密码、动态码，以及是否重置签名密钥 */
export interface VerifyResult extends EncryptionApi.Verification {
  resetSigningKey: boolean;
}

/**
 * 历史主密钥在最近一次重新加密统计里还剩多少密文：
 * notCounted 没跑过；running 正在统计；incomplete 任务失败、统计不完整；
 * beforeRetired 统计早于这把主密钥被换下，数字不能说明现在的情况；counted 可作为能否删除的依据。
 */
export type RemainingState = 'beforeRetired' | 'counted' | 'incomplete' | 'notCounted' | 'running';

export function historyRemaining(
  key: EncryptionApi.MasterKey,
  rewrap: EncryptionApi.Rewrap | null,
): { count: number; state: RemainingState } {
  if (!rewrap) return { count: 0, state: 'notCounted' };
  const count = rewrap.remaining?.[key.ref] ?? 0;
  if (rewrap.state === 'running') return { count, state: 'running' };
  if (rewrap.state === 'failed') return { count, state: 'incomplete' };
  if (key.retiredAt && Date.parse(rewrap.startedAt) < Date.parse(key.retiredAt)) {
    return { count, state: 'beforeRetired' };
  }
  return { count, state: 'counted' };
}
