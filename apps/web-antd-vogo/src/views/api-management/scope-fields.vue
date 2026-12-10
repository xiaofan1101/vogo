<script setup lang="ts">
import type { APIOption, APIScope } from '#/api/open-api';

import { onMounted, ref, watch } from 'vue';

import { getAPIBindingOptionsApi } from '#/api/open-api';
import { $t } from '#/locales';
defineOptions({ name: 'APIBusinessScope' });
const props = defineProps<{ kind?: string; publicMode?: boolean; value: APIScope }>();
const emit = defineEmits<{ change: [APIScope] }>();
const apps = ref<APIOption[]>([]);
const environments = ref<APIOption[]>([]);
const namespaces = ref<APIOption[]>([]);
const jobs = ref<APIOption[]>([]);
const t = (key: string) => $t(`api-management.${key}`);
const options = (items: APIOption[]) => items.map((item) => ({ label: item.name, value: item.id }));
const requests: Record<string, number> = {};
function optionTarget(kind: string) {
  if (kind === 'app') return apps;
  if (kind === 'environment') return environments;
  if (kind === 'namespace') return namespaces;
  return jobs;
}
function optionParent(kind: string) {
  if (kind === 'environment') return props.value.configAppId;
  if (kind === 'namespace') return props.value.configEnvironmentId;
  return '0';
}
async function load(kind: string, keyword = '') {
  const target = optionTarget(kind);
  const parent = optionParent(kind);
  if ((kind === 'environment' || kind === 'namespace') && (!parent || parent === '0')) {
    target.value = [];
    return;
  }
  const sequence = (requests[kind] ?? 0) + 1;
  requests[kind] = sequence;
  const result = await getAPIBindingOptionsApi(kind, keyword, parent);
  if (requests[kind] === sequence) target.value = result.items;
}
function update(key: keyof APIScope, value: string | string[] | undefined) {
  const next = { ...props.value, [key]: value ?? '0' };
  if (key === 'configAppId') {
    next.configEnvironmentId = '0';
    next.namespaceScopes = [];
  }
  if (key === 'configEnvironmentId') next.namespaceScopes = [];
  emit('change', next as APIScope);
}
watch(
  () => props.value.configAppId,
  () => load('environment'),
);
watch(
  () => props.value.configEnvironmentId,
  () => load('namespace'),
);
onMounted(async () => {
  await Promise.all([load('app'), load('job'), load('environment'), load('namespace')]);
});
</script>
<template>
  <div class="api-scope-fields">
    <template v-if="!kind || kind.startsWith('openapi:config:')">
      <a-form-item :label="t('app')">
        <a-select
          :value="value.configAppId === '0' ? undefined : value.configAppId"
          allow-clear
          show-search
          :filter-option="false"
          :options="options(apps)"
          :placeholder="t('selectApp')"
          @search="load('app', $event)"
          @change="update('configAppId', $event as string)"
        />
      </a-form-item>
      <a-form-item :label="t('environment')">
        <a-select
          :value="value.configEnvironmentId === '0' ? undefined : value.configEnvironmentId"
          :disabled="!value.configAppId || value.configAppId === '0'"
          allow-clear
          show-search
          :filter-option="false"
          :options="options(environments)"
          :placeholder="t('selectEnvironment')"
          @search="load('environment', $event)"
          @change="update('configEnvironmentId', $event as string)"
        />
      </a-form-item>
      <a-form-item
        :label="t('namespaces')"
        :extra="t(publicMode ? 'publicNamespaces' : 'tokenNamespaces')"
      >
        <a-select
          :value="value.namespaceScopes"
          mode="tags"
          :disabled="!value.configEnvironmentId || value.configEnvironmentId === '0'"
          :filter-option="false"
          :options="options(namespaces)"
          :placeholder="t('selectNamespaces')"
          @search="load('namespace', $event)"
          @change="update('namespaceScopes', $event as string[])"
        />
      </a-form-item>
    </template>
    <a-form-item
      v-if="!kind || kind === 'openapi:job:trigger'"
      :label="t('job')"
      :extra="t('jobScopeHelp')"
    >
      <a-select
        :value="value.jobId === '0' ? undefined : value.jobId"
        allow-clear
        show-search
        :filter-option="false"
        :options="options(jobs)"
        :placeholder="t('selectJob')"
        @search="load('job', $event)"
        @change="update('jobId', $event as string)"
      />
    </a-form-item>
  </div>
</template>
