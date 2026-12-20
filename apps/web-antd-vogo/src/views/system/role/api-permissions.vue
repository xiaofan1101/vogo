<script setup lang="ts">
import type { CheckboxChangeEvent } from 'ant-design-vue/es/checkbox/interface';

import type { RoleApi } from '#/api/system/role';

import { computed, ref, watch } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { $t } from '#/locales';

defineOptions({ name: 'RoleAPIPermissions' });
const props = defineProps<{ apis: RoleApi.OpenAPI[]; disabled?: boolean; value: string[] }>();
const emit = defineEmits<{ change: [string[]] }>();
const onlyGranted = ref(false);
const search = ref('');
const selected = ref<string[]>([]);
const service = ref('all');
const detail = ref<RoleApi.OpenAPI>();
const text = (key: string) => $t(`role-permissions.${key}`);
const name = (api: RoleApi.OpenAPI) => api.name;
const services = computed(() => [
  'all',
  ...new Set(props.apis.map((api) => api.service).filter(Boolean)),
]);
function serviceName(code: string) {
  if (code === 'all') return text('services.all');
  const api = props.apis.find((api) => api.service === code);
  return api?.serviceName || code;
}
const staleGrants = computed(() =>
  props.value.filter((code) => !props.apis.some((api) => api.code === code)),
);
watch(services, (items) => {
  if (!items.includes(service.value)) service.value = 'all';
});
const visible = computed(() =>
  props.apis.filter(
    (api) =>
      (service.value === 'all' || api.service === service.value) &&
      (!onlyGranted.value || props.value.includes(api.code)) &&
      [name(api), api.path, api.code, api.method]
        .join(' ')
        .toLowerCase()
        .includes(search.value.trim().toLowerCase()),
  ),
);
watch([service, search, onlyGranted], () => {
  selected.value = [];
});
watch(visible, (apis) => {
  selected.value = selected.value.filter((id) => apis.some((api) => api.code === id));
});
function grant(codes: string[], enabled: boolean) {
  emit(
    'change',
    enabled
      ? [
          ...new Set([
            ...props.value,
            ...codes.filter((code) => props.apis.some((api) => api.code === code && api.enabled)),
          ]),
        ]
      : props.value.filter((code) => !codes.includes(code)),
  );
}
</script>
<template>
  <div class="permission-split">
    <aside class="permission-nav">
      <div class="nav-label">
        {{ text('openServices') }}<span>{{ apis.length }}</span>
      </div>
      <nav :aria-label="text('openServices')">
        <button
          v-for="item in services"
          :key="item"
          :class="{ active: service === item }"
          @click="service = item"
        >
          <span>{{ serviceName(item) }}</span
          ><small
            >{{
              apis.filter(
                (api) => (item === 'all' || api.service === item) && value.includes(api.code),
              ).length
            }}
            / {{ apis.filter((api) => item === 'all' || api.service === item).length }}</small
          >
        </button>
      </nav>
      <div class="nav-bottom">
        <IconifyIcon icon="lucide:key-round" /><strong>{{ text('credentialAndRole') }}</strong>
        <p>{{ text('credentialRule') }}</p>
      </div>
    </aside>
    <section class="permission-main">
      <div class="permission-section-head">
        <div>
          <span class="muted">{{ text('api') }}</span>
          <h2>{{ serviceName(service) }}</h2>
          <p>{{ text('apiDescription') }}</p>
        </div>
        <div class="permission-metric">
          <strong>{{ value.length }}</strong
          ><span>{{ text('allowedCalls') }}</span>
        </div>
      </div>
      <a-alert
        v-if="staleGrants.length"
        type="warning"
        show-icon
        :message="$t('api-management.staleGrants')"
      >
        <template #action>
          <a-button :disabled="disabled" @click="grant(staleGrants, false)">
            {{ text('revoke') }}
          </a-button>
        </template>
      </a-alert>
      <div class="permission-search">
        <a-input v-model:value="search" allow-clear :placeholder="text('findAPIs')">
          <template #prefix><IconifyIcon icon="lucide:search" /></template> </a-input
        ><a-checkbox v-model:checked="onlyGranted">{{ text('onlyGranted') }}</a-checkbox>
      </div>
      <div class="permission-batch">
        <a-checkbox
          :disabled="disabled || !visible.length"
          :checked="visible.length > 0 && selected.length === visible.length"
          :indeterminate="selected.length > 0 && selected.length < visible.length"
          @change="
            (event: CheckboxChangeEvent) =>
              (selected = event.target.checked ? visible.map((api) => api.code) : [])
          "
        >
          {{ text('selectResults') }} </a-checkbox
        ><span class="muted">{{ text('selected') }} {{ selected.length }}</span>
        <div class="batch-actions">
          <a-button :disabled="disabled || !selected.length" @click="grant(selected, true)">
            {{ text('allowCall') }} </a-button
          ><a-button :disabled="disabled || !selected.length" @click="grant(selected, false)">
            {{ text('revoke') }}
          </a-button>
        </div>
      </div>
      <div class="permission-scroll">
        <a-empty v-if="!visible.length" :description="$t('api-management.registrationRequired')" />
        <article v-for="api in visible" :key="api.code" class="api-card">
          <div class="api-card-main">
            <a-checkbox
              :checked="selected.includes(api.code)"
              :disabled="disabled"
              @change="
                (event: CheckboxChangeEvent) =>
                  (selected = event.target.checked
                    ? [...selected, api.code]
                    : selected.filter((code) => code !== api.code))
              "
            >
              <strong>{{ name(api) }}</strong> </a-checkbox
            ><a-tag>{{ text(`kinds.${api.kind}`) }}</a-tag
            ><a-button
              class="api-grant"
              :type="value.includes(api.code) ? 'primary' : 'default'"
              :ghost="value.includes(api.code)"
              :disabled="disabled || (!api.enabled && !value.includes(api.code))"
              @click="grant([api.code], !value.includes(api.code))"
            >
              <IconifyIcon :icon="value.includes(api.code) ? 'lucide:check' : 'lucide:plus'" />{{
                text(value.includes(api.code) ? 'granted' : 'notGranted')
              }}
            </a-button>
          </div>
          <div class="api-path">
            <a-tag color="blue">{{ api.method }}</a-tag
            ><code>{{ api.path }}</code>
          </div>
          <p v-if="!api.enabled">{{ $t('api-management.disabledAPI') }}</p>
          <div class="api-card-foot">
            <span class="muted"
              ><IconifyIcon icon="lucide:key-round" />{{
                text(`credentials.${api.credential}`)
              }}</span
            ><a-button type="link" @click="detail = api">{{ text('details') }}</a-button>
          </div>
        </article>
      </div>
      <p class="permission-note">
        <IconifyIcon icon="lucide:shield-check" />{{ text('externalBoundary') }}
      </p>
    </section>
    <a-drawer
      :open="!!detail"
      :title="detail && name(detail)"
      width="min(520px, 90vw)"
      @close="detail = undefined"
    >
      <template v-if="detail">
        <a-tag color="blue">{{ detail.method }}</a-tag>
        <p class="break-all font-mono">{{ detail.path }}</p>
        <a-divider />
        <p>{{ text('permissionCode') }}</p>
        <code>{{ detail.code }}</code
        ><a-divider />
        <p>{{ text('credentialRule') }}</p>
        <p>{{ text('externalBoundary') }}</p>
        <a-alert type="info" show-icon :message="text('apiRevocation')" />
      </template>
    </a-drawer>
  </div>
</template>
