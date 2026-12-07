import type { ProfilingApi } from '#/api/profiling';

import { formatDate, formatDateTime } from '@vben/utils';

import { $t } from '#/locales';
import { formatFileSize } from '#/utils/format-file-size';

/** 采集弹窗里剖析类型的顺序。 */
export const PROFILE_TYPES: readonly ProfilingApi.ProfileType[] = [
  'cpu',
  'heap',
  'goroutine',
  'mutex',
  'block',
];

/** 采集弹窗默认勾选的剖析：CPU、堆内存、协程开销小、最常用；锁竞争、阻塞要临时打开采样，按需再选。 */
export const DEFAULT_PROFILE_TYPES: readonly ProfilingApi.ProfileType[] = [
  'cpu',
  'heap',
  'goroutine',
];

/** 按时长采集的剖析类型；其余取快照。 */
const TIMED_TYPES = new Set<ProfilingApi.ProfileType>(['block', 'cpu', 'mutex']);

/** 等待或采集中的状态：列表里有这类记录时自动刷新。 */
export const ACTIVE_STATUSES = new Set<ProfilingApi.Status>(['collecting', 'pending']);

export const STATUS_COLORS: Record<ProfilingApi.Status, string> = {
  collecting: 'processing',
  done: 'success',
  expired: 'warning',
  failed: 'error',
  pending: 'default',
};

export function isTimed(profileType: ProfilingApi.ProfileType): boolean {
  return TIMED_TYPES.has(profileType);
}

export function t(key: string, params?: Record<string, unknown>): string {
  return params ? $t(`operations.profiling.${key}`, params) : $t(`operations.profiling.${key}`);
}

export function profileTypeLabel(profileType: string): string {
  return t(`profileTypeLabels.${profileType}`);
}

export function statusLabel(status: string): string {
  return t(`statuses.${status}`);
}

export function formatProfilingTime(value: string): string {
  return value ? formatDateTime(value) : '—';
}

/** 有按时长采集的剖析时显示共用的采集时长，例如「30 秒窗口」；只有快照时为空。 */
export function windowSummary(item: Pick<ProfilingApi.Item, 'profileTypes' | 'seconds'>): string {
  return item.profileTypes.some((type) => isTimed(type))
    ? t('window', { seconds: item.seconds })
    : '';
}

const NANOS_PER_MICRO = 1e3;
const NANOS_PER_MILLI = 1e6;
const NANOS_PER_SECOND = 1e9;

function trimNumber(value: number): string {
  return Number.isInteger(value) ? String(value) : value.toFixed(2);
}

/** 按剖析的单位显示取值：时间（纳秒）、字节，其余按个数。 */
export function formatSampleValue(value: number, unit: string): string {
  if (unit === 'nanoseconds') {
    const absolute = Math.abs(value);
    if (absolute >= NANOS_PER_SECOND) return `${trimNumber(value / NANOS_PER_SECOND)} s`;
    if (absolute >= NANOS_PER_MILLI) return `${trimNumber(value / NANOS_PER_MILLI)} ms`;
    if (absolute >= NANOS_PER_MICRO) return `${trimNumber(value / NANOS_PER_MICRO)} µs`;
    return `${value} ns`;
  }
  if (unit === 'bytes') {
    return value < 0 ? `-${formatFileSize(-value)}` : formatFileSize(value);
  }
  return value.toLocaleString();
}

/** 占总量的百分比，保留一位小数。 */
export function formatPercent(value: number, total: number): string {
  if (total <= 0) return '0%';
  return `${((value / total) * 100).toFixed(1)}%`;
}

/** 函数名去掉包路径，只留最后一段（例如 vogo/internal/x.Fn 显示为 x.Fn）。 */
export function shortFunctionName(name: string): string {
  const slash = name.lastIndexOf('/');
  return slash === -1 ? name : name.slice(slash + 1);
}

/** 协程堆栈的标题：跳过 runtime 里的等待函数（gopark 等），取第一个业务或标准库函数，去掉文件和行号。 */
export function stackTitle(frames: readonly string[]): string {
  const names = frames.map((frame) => frame.replace(/ \(.*\)$/, ''));
  const title = names.find((name) => !name.startsWith('runtime.')) ?? names[0] ?? '';
  return shortFunctionName(title);
}

const UNSAFE_FILE_NAME = /[^\w.-]+/g;

/** 下载文件名：对象名和采集时间，与服务端给的文件名一致。 */
export function bundleFileName(
  scope: ProfilingApi.Scope,
  item: Pick<ProfilingApi.Item, 'createdAt' | 'targetId' | 'targetName'>,
): string {
  const name = item.targetName.replaceAll(UNSAFE_FILE_NAME, '_');
  const target = name && name !== '_' ? name : `${scope}-${item.targetId}`;
  const time = formatDate(item.createdAt, 'YYYYMMDD-HHmmss');
  return `${target}-${time}.zip`;
}

/** 火焰图里的一个方块：横向位置和宽度是占当前根节点的比例。 */
export interface FlameRect {
  key: string;
  depth: number;
  x: number;
  width: number;
  node: ProfilingApi.FlameNode;
}

/** 窄于这个比例的方块不画（看不见也点不中），放大后再显示。 */
const MIN_RECT_WIDTH = 0.002;

/** 以 root 为全宽排出火焰图的方块：根在第 0 行，子节点按服务端给的顺序（占用从大到小）从左往右排。 */
export function layoutFlame(root: ProfilingApi.FlameNode): FlameRect[] {
  const rects: FlameRect[] = [];
  if (root.value <= 0) return rects;
  const visit = (node: ProfilingApi.FlameNode, depth: number, x: number, key: string) => {
    const width = node.value / root.value;
    if (width < MIN_RECT_WIDTH) return;
    rects.push({ depth, key, node, width, x });
    let offset = x;
    (node.children ?? []).forEach((child, index) => {
      visit(child, depth + 1, offset, `${key}.${index}`);
      offset += child.value / root.value;
    });
  };
  visit(root, 0, 0, '0');
  return rects;
}

/** 火焰图方块的颜色：按函数所在的包取暖色系里的一个色相，同一个包颜色相同。 */
export function flameColor(name: string): string {
  const pkg = shortFunctionName(name).split('.')[0] ?? name;
  let hash = 0;
  for (const char of pkg) {
    hash = (hash * 31 + (char.codePointAt(0) ?? 0)) % 997;
  }
  const hue = 8 + (hash % 42);
  const lightness = 62 + (hash % 12);
  return `hsl(${hue} 78% ${lightness}%)`;
}
