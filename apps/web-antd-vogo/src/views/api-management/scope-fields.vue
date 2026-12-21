<script setup lang="ts">
import type { APIOption, APIScope, APIScopeNames } from '#/api/open-api';
import type { RemoteOption } from '#/composables/use-remote-options';

import { computed, onMounted, watch } from 'vue';

import { getAPIBindingOptionsApi } from '#/api/open-api';
import { useRemoteOptions } from '#/composables/use-remote-options';
import { $t } from '#/locales';

defineOptions({ name: 'APIBusinessScope' });
/** codes 是要授权的接口：只显示这些接口用得到的范围；不传时配置和任务都显示。names 是已选对象的名称，回显用。 */
const props = defineProps<{
  codes?: string[];
  names?: APIScopeNames;
  publicMode?: boolean;
  value: APIScope;
}>();
const emit = defineEmits<{ change: [APIScope] }>();
const t = (key: string) => $t(`api-management.${key}`);
const toOptions = (items: APIOption[]): RemoteOption[] =>
  items.map((item) => ({ label: item.name, value: item.id }));
const chosen = (value: string) => (value && value !== '0' ? [value] : []);
// 已选对象可能不在第一页搜索结果里：按服务端给的名称补上，查不到名称（对象已删除）时显示编号。
const resolver =
  (value: () => string, name: () => string | undefined) => async (values: string[]) => {
    const label = name();
    return values.includes(value()) && label ? [{ label, value: value() }] : [];
  };
// 按类型搜一页可选对象。
async function searchOptions(kind: string, keyword: string, parent = '0') {
  const { items } = await getAPIBindingOptionsApi(kind, keyword, parent);
  return toOptions(items);
}

const apps = useRemoteOptions(
  (keyword) => searchOptions('app', keyword),
  resolver(
    () => props.value.configAppId,
    () => props.names?.configAppName,
  ),
);
const environments = useRemoteOptions(
  async (keyword) => {
    const parent = props.value.configAppId;
    if (!parent || parent === '0') return [];
    return searchOptions('environment', keyword, parent);
  },
  resolver(
    () => props.value.configEnvironmentId,
    () => props.names?.configEnvironmentName,
  ),
);
const namespaces = useRemoteOptions(async (keyword) => {
  const parent = props.value.configEnvironmentId;
  if (!parent || parent === '0') return [];
  return searchOptions('namespace', keyword, parent);
});
const jobs = useRemoteOptions(
  (keyword) => searchOptions('job', keyword),
  resolver(
    () => props.value.jobId,
    () => props.names?.jobName,
  ),
);
const { optionsWith: appOptions, search: searchApps } = apps;
const { optionsWith: environmentOptions, search: searchEnvironments } = environments;
const { optionsWith: namespaceOptions, search: searchNamespaces } = namespaces;
const { optionsWith: jobOptions, search: searchJobs } = jobs;

const showConfig = computed(
  () => !props.codes || props.codes.some((code) => code.startsWith('openapi:config:')),
);
const showJob = computed(() => !props.codes || props.codes.includes('openapi:job:trigger'));

function update(key: keyof APIScope, value: string | string[] | undefined) {
  const next = { ...props.value, [key]: value ?? '0' };
  if (key === 'configAppId') {
    next.configEnvironmentId = '0';
    next.namespaceScopes = [];
  }
  if (key === 'configEnvironmentId') next.namespaceScopes = [];
  if (key === 'namespaceScopes') next.namespaceScopes = (value as string[] | undefined) ?? [];
  emit('change', next as APIScope);
}
function loadConfig() {
  void apps.resolve(chosen(props.value.configAppId));
  void environments.resolve(chosen(props.value.configEnvironmentId));
  void searchApps();
  void searchEnvironments();
  void searchNamespaces();
}
function loadJobs() {
  void jobs.resolve(chosen(props.value.jobId));
  void searchJobs();
}
watch(
  () => props.value.configAppId,
  () => void searchEnvironments(),
);
watch(
  () => props.value.configEnvironmentId,
  () => void searchNamespaces(),
);
watch(showConfig, (visible) => visible && loadConfig());
watch(showJob, (visible) => visible && loadJobs());
onMounted(() => {
  if (showConfig.value) loadConfig();
  if (showJob.value) loadJobs();
});
</script>
<template>
  <div class="api-scope-fields">
    <template v-if="showConfig">
      <a-form-item :label="t('app')">
        <a-select
          :value="value.configAppId === '0' ? undefined : value.configAppId"
          allow-clear
          show-search
          :filter-option="false"
          :options="appOptions(chosen(value.configAppId))"
          :placeholder="t('selectApp')"
          @search="searchApps"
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
          :options="environmentOptions(chosen(value.configEnvironmentId))"
          :placeholder="t('selectEnvironment')"
          @search="searchEnvironments"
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
          :options="namespaceOptions(value.namespaceScopes)"
          :placeholder="t('selectNamespaces')"
          @search="searchNamespaces"
          @change="update('namespaceScopes', $event as string[])"
        />
      </a-form-item>
    </template>
    <a-form-item v-if="showJob" :label="t('job')" :extra="t('jobScopeHelp')">
      <a-select
        :value="value.jobId === '0' ? undefined : value.jobId"
        allow-clear
        show-search
        :filter-option="false"
        :options="jobOptions(chosen(value.jobId))"
        :placeholder="t('selectJob')"
        @search="searchJobs"
        @change="update('jobId', $event as string)"
      />
    </a-form-item>
  </div>
</template>
