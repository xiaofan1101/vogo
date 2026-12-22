import type { InjectionKey, MaybeRefOrGetter } from 'vue';

import type { FieldAccess, FieldMode } from '#/api/core/field-access';

import { computed, inject, onActivated, onMounted, provide, shallowRef, toValue, watch } from 'vue';

import { useAccessStore } from '@vben/stores';

import { getFieldAccessApi } from '#/api/core/field-access';
const current = shallowRef<FieldAccess>();
const owner = shallowRef<null | string>();
let generation = 0;
let pending: Promise<void> | undefined;
const resourceKey: InjectionKey<MaybeRefOrGetter<string>> = Symbol('field-resource');
function normalize(key: unknown): string {
  if (Array.isArray(key)) return key.map((item) => normalize(item)).join('.');
  if (typeof key !== 'string' && typeof key !== 'number') return '';
  return String(key)
    .replace(/^filter\./, '')
    .replaceAll(/_([a-z])/g, (_, c: string) => c.toUpperCase());
}
/** 同一字段映射到多个后端字段时取最严格的权限。 */
function strictestMode(modes: ReadonlySet<FieldMode>): FieldMode {
  if (modes.has('hidden')) return 'hidden';
  return modes.has('readonly') ? 'readonly' : 'editable';
}
const aliases: Record<string, string[]> = {
  // 邮箱验证状态随邮箱字段授权，账号锁定标记也受锁定时间的可见性约束。
  emailVerified: ['email', 'emailVerified'],
  isLocked: ['isLocked', 'lockedUntil'],
  // 已完成分片 = 成功分片 + 失败分片，任一来源字段隐藏时后端不返回它，这一列一并隐藏。
  completedShards: ['successShards', 'failedShards'],
  validityRange: ['validFrom', 'validUntil'],
  validityState: ['validFrom', 'validUntil'],
  createdFrom: ['createdAt'],
  createdTo: ['createdAt'],
  beginTime: ['createdAt'],
  endTime: ['createdAt'],
  createdRange: ['createdAt'],
  postId: ['postIds'],
  // Agent 节点的运行状态和启停开关是同一个字段的两种展示。
  runStatus: ['status'],
  deletedBy: ['deletedBy', 'deletedByName'],
};
export async function refreshFieldAccess() {
  const session = useAccessStore().browserSession;
  if (owner.value !== session) {
    owner.value = session;
    current.value = undefined;
    pending = undefined;
    generation++;
  }
  if (!session) return;
  if (pending) return pending;
  const revision = ++generation;
  pending = getFieldAccessApi()
    .then((value) => {
      if (revision === generation) current.value = value;
    })
    .finally(() => {
      if (revision === generation) pending = undefined;
    });
  return pending;
}
export function useFieldAccess(resource?: MaybeRefOrGetter<string>) {
  const inherited = inject(resourceKey, '');
  const scope = resource ?? inherited;
  if (resource !== undefined) {
    provide(resourceKey, scope);
    const load = () => {
      void refreshFieldAccess().catch(() => {
        /* Request client reports failure; fields remain closed. */
      });
    };
    onMounted(load);
    onActivated(load);
    watch(() => useAccessStore().browserSession, load);
  }
  const mode = (key: unknown, override?: string) => {
    const name = normalize(key);
    const res = override ?? toValue(scope);
    if (!res || !name) return 'editable';
    if (!current.value) return 'hidden';
    const values = new Set(
      (aliases[name] ?? [name]).map((field) => {
        const [root = field] = field.split('.');
        return (
          current.value?.modes[res]?.[field] ?? current.value?.modes[res]?.[root] ?? 'editable'
        );
      }),
    );
    return strictestMode(values);
  };
  return {
    resource: computed(() => toValue(scope)),
    mode,
    canView: (key: unknown, override?: string) => mode(key, override) !== 'hidden',
    canEdit: (key: unknown, override?: string) => mode(key, override) === 'editable',
    ready: computed(() => !!current.value),
  };
}
/** Omit controls that the UI cannot edit. Direct/tampered requests are still
 * compared with locked stored values by the backend and rejected on change. */
export function fieldAwarePayload(method: string, url: string, data: unknown) {
  if (
    !current.value ||
    !data ||
    typeof data !== 'object' ||
    Array.isArray(data) ||
    data instanceof FormData
  )
    return data;
  const route = current.value.routes[`${method.toUpperCase()} ${url.split('?')[0]}`];
  if (!route) return data;
  const result = { ...data } as Record<string, unknown>;
  for (const [key, ref] of Object.entries(route.inputs)) {
    const split = ref.indexOf('.');
    const resource = ref.slice(0, split);
    const field = ref.slice(split + 1);
    if (['hidden', 'readonly'].includes(current.value.modes[resource]?.[field] ?? 'editable')) {
      omitField(result, key.split('.'));
    }
  }
  return result;
}

function omitField(parent: Record<string, unknown>, parts: string[]) {
  const [segment, ...rest] = parts;
  if (!segment) return;
  const key = segment.replace(/\[\]$/, '');
  if (rest.length === 0) {
    Reflect.deleteProperty(parent, key);
    return;
  }
  const value = parent[key];
  if (Array.isArray(value)) {
    parent[key] = value.map((item) => {
      if (!item || typeof item !== 'object') return item;
      const copy = { ...item };
      omitField(copy, rest);
      return copy;
    });
  } else if (value && typeof value === 'object') {
    const copy = { ...value };
    omitField(copy, rest);
    parent[key] = copy;
  }
}
