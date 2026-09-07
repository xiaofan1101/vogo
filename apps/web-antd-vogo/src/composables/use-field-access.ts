import {
  computed,
  inject,
  type InjectionKey,
  type MaybeRefOrGetter,
  onActivated,
  onMounted,
  provide,
  shallowRef,
  toValue,
  watch,
} from 'vue';

import { useAccessStore } from '@vben/stores';

import { type FieldAccess, getFieldAccessApi } from '#/api/core/field-access';
const current = shallowRef<FieldAccess>();
const owner = shallowRef<null | string>();
let generation = 0;
let pending: Promise<void> | undefined;
const resourceKey: InjectionKey<MaybeRefOrGetter<string>> = Symbol('field-resource');
function normalize(key: unknown): string {
  if (Array.isArray(key)) return key.map(normalize).join('.');
  return String(key ?? '')
    .replace(/^filter\./, '')
    .replace(/_([a-z])/g, (_, c: string) => c.toUpperCase());
}
const aliases: Record<string, string[]> = {
  validity: ['validFrom', 'validUntil'],
  validityRange: ['validFrom', 'validUntil'],
  accountValidity: ['validFrom', 'validUntil'],
  validityState: ['validFrom', 'validUntil'],
  createdFrom: ['createdAt'],
  createdTo: ['createdAt'],
  beginTime: ['createdAt'],
  endTime: ['createdAt'],
  createdRange: ['createdAt'],
  postId: ['postIds'],
  deletedBy: ['deletedBy', 'deletedByName'],
};
export async function refreshFieldAccess() {
  const token = useAccessStore().accessToken;
  if (owner.value !== token) {
    owner.value = token;
    current.value = undefined;
    pending = undefined;
    generation++;
  }
  if (!token) return;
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
    watch(() => useAccessStore().accessToken, load);
  }
  const mode = (key: unknown, override?: string) => {
    const name = normalize(key);
    const res = override ?? toValue(scope);
    if (!res || !name) return 'editable';
    if (!current.value) return 'hidden';
    const values = (aliases[name] ?? [name]).map(
      (field) =>
        current.value?.modes[res]?.[field] ??
        current.value?.modes[res]?.[field.split('.')[0]!] ??
        'editable',
    );
    return values.includes('hidden')
      ? 'hidden'
      : values.includes('readonly')
        ? 'readonly'
        : 'editable';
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
  if (!rest.length) {
    delete parent[key];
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
