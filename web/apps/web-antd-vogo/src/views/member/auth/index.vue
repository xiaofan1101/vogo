<script setup lang="ts">
import type {
  MemberAuthHealth,
  MemberProviderConfig,
  MemberProviderSave,
  MemberSMSConfig,
} from '#/api/member/auth';

import { computed, onMounted, reactive, ref } from 'vue';
import { useRoute } from 'vue-router';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import {
  createMemberProviderApi,
  getMemberAuthHealthApi,
  getMemberAvailableAppsApi,
  getMemberProvidersApi,
  getMemberSMSConfigApi,
  grantMemberAppApi,
  retryMemberRevokeApi,
  updateMemberProviderApi,
  updateMemberSMSConfigApi,
} from '#/api/member/auth';
import { getSmsTemplateListApi } from '#/api/notification-center/sms';
import { getTenantListApi } from '#/api/tenant/tenant';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import DictTag from '#/components/dict-tag.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { referenceOptionsResolver } from '#/composables/use-reference-labels';
import { useRemoteOptions } from '#/composables/use-remote-options';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';

defineOptions({ name: 'MemberLoginConfiguration' });
const health = ref<MemberAuthHealth>();
const hasHealthIssues = computed(() => !!health.value && health.value.failedRevocations.length > 0);
async function retryRevoke(id: string) {
  await retryMemberRevokeApi(id);
  health.value = await getMemberAuthHealthApi();
}
const route = useRoute();
const platform = computed(() => route.name === 'PlatformMemberOAuthApps');
const t = (key: string, values: Record<string, number | string> = {}) =>
  $t(`member-auth.${key}`, values);
const { hasAccessByCodes } = useAccess();
const can = (suffix: string) =>
  hasAccessByCodes([
    `${platform.value ? 'platform:member-oauth-app' : 'member:oauth-provider'}:${suffix}`,
  ]);
const smsCan = (suffix: string) => hasAccessByCodes([`member:sms-login:${suffix}`]);
const apps = ref<MemberProviderConfig[]>([]);
const busy = ref(false);
const grantOpen = ref(false);
const open = ref(false);
const rows = ref<MemberProviderConfig[]>([]);
// 短信模板和授权租户的下拉先列第一页，输入关键字再到后端搜：一次只取一页时，后面的记录选不到。
const templateSearch = useRemoteOptions(
  async (keyword) => {
    const r = await getSmsTemplateListApi({
      keyword: keyword || undefined,
      page: 1,
      pageSize: 100,
      status: 1,
    });
    return r.items.map((x) => ({ value: x.id, label: `${x.name} (${x.code})` }));
  },
  referenceOptionsResolver('sms_template', (item) => `${item.fields.name} (${item.fields.code})`),
);
const tenantSearch = useRemoteOptions(async (keyword) => {
  const r = await getTenantListApi({ name: keyword || undefined, page: 1, pageSize: 100 });
  return r.items.map((x) => ({ value: x.id, label: `${x.name} (${x.id})` }));
});
/** 还没选短信模板时后端存的是 0，界面按未选择显示。 */
const selectedTemplateId = computed({
  get: () => (sms.value?.templateId === '0' ? undefined : sms.value?.templateId),
  set: (id) => {
    if (sms.value) sms.value.templateId = id || '0';
  },
});
const templates = computed(() =>
  templateSearch.optionsWith(selectedTemplateId.value ? [selectedTemplateId.value] : []),
);
const tenants = computed(() =>
  tenantSearch.optionsWith(appGrant.tenantId ? [appGrant.tenantId] : []),
);
const appGrant = reactive({ appId: '', tenantId: '', enabled: true });
const form = ref<MemberProviderSave>({});
const sms = ref<MemberSMSConfig>();
const prefixes = ref('+86');
const providers = [
  'wechat_open',
  'wechat_mp',
  'qq',
  'douyin',
  'alipay',
  'github',
  'google',
  'apple',
];
const columns = computed(() => [
  { key: 'provider', dataIndex: 'provider', title: t('provider'), width: 180 },
  { dataIndex: 'name', title: t('name'), width: LIST_WIDTH.name },
  { key: 'mode', dataIndex: 'mode', title: t('mode'), width: 170 },
  {
    key: 'callbackUrl',
    dataIndex: 'callbackUrl',
    title: t('callbackUrl'),
    width: 320,
    ellipsis: true,
  },
  { key: 'scenes', dataIndex: 'scenes', title: t('scenes'), width: 220 },
  {
    customRender: renderDateTimeCell,
    key: 'migrationUntil',
    dataIndex: 'migrationUntil',
    title: t('migrationUntil'),
    width: 240,
  },
  { key: 'appStage', title: $t('listColumns.appStage'), width: 180 },
  { key: 'status', title: t('status'), width: LIST_WIDTH.status },
  createActionColumn(2),
]);
const applicableApps = computed(() =>
  apps.value
    .filter((a) => a.provider === form.value.provider)
    .map((a) => ({ value: a.id, label: `${a.name} (${a.id})` })),
);
async function load() {
  busy.value = true;
  try {
    const jobs: Promise<unknown>[] = [];
    if (can('list'))
      jobs.push(
        getMemberProvidersApi(platform.value).then((r) => {
          rows.value = r.items;
        }),
      );
    if (!platform.value && can('list'))
      jobs.push(
        getMemberAvailableAppsApi().then((r) => {
          apps.value = r.items;
        }),
      );
    if (!platform.value && smsCan('view'))
      jobs.push(
        getMemberSMSConfigApi().then((r) => {
          sms.value = r;
          prefixes.value = r.allowedPrefixes.join(', ');
          // 已选的模板可能不在下拉第一页（只列前 100 个启用的）：补上名称，不只显示编号。
          if (selectedTemplateId.value && hasAccessByCodes(['sms:template:list']))
            void templateSearch.resolve([selectedTemplateId.value]);
        }),
      );
    if (!platform.value && can('list'))
      jobs.push(
        getMemberAuthHealthApi().then((r) => {
          health.value = r;
        }),
      );
    await Promise.all(jobs);
  } finally {
    busy.value = false;
  }
}
function edit(row?: MemberProviderConfig) {
  form.value = row
    ? { ...row, migrationDays: 7 }
    : {
        provider: 'wechat_open',
        name: '',
        mode: 'custom',
        status: 2,
        version: 0,
        allowRegistration: false,
        subjectType: 'open_id',
        migrationDays: 7,
      };
  open.value = true;
}
async function save() {
  busy.value = true;
  try {
    const { id: recordId, ...writeFields } = form.value;
    await (recordId
      ? updateMemberProviderApi({ ...writeFields, id: recordId }, platform.value)
      : createMemberProviderApi(writeFields, platform.value));
    form.value = {};
    open.value = false;
    message.success(t('saved'));
    await load();
  } finally {
    busy.value = false;
  }
}
async function loadTemplates() {
  if (!hasAccessByCodes(['sms:template:list'])) return;
  await templateSearch.search();
}
async function saveSMS() {
  if (!sms.value) return;
  busy.value = true;
  try {
    await updateMemberSMSConfigApi({
      ...sms.value,
      allowedPrefixes: prefixes.value.split(/[,\s]+/).filter(Boolean),
    });
    message.success(t('saved'));
    await load();
  } finally {
    busy.value = false;
  }
}
async function grants(row: MemberProviderConfig) {
  appGrant.appId = row.id;
  appGrant.tenantId = '';
  appGrant.enabled = true;
  grantOpen.value = true;
  if (hasAccessByCodes(['tenant:list'])) {
    await tenantSearch.search();
  }
}
async function saveGrant() {
  busy.value = true;
  try {
    await grantMemberAppApi(appGrant);
    grantOpen.value = false;
    message.success(t('saved'));
  } finally {
    busy.value = false;
  }
}
onMounted(() => {
  void load();
  if (!platform.value && smsCan('view')) void loadTemplates();
});
</script>

<template>
  <BusinessDataView :title="platform ? t('platformTitle') : t('title')">
    <template #extra>
      <a-popover :title="t('setupHelp')" trigger="click" placement="bottomRight">
        <template #content>
          <div class="auth-help">
            <p>
              {{ t(platform ? 'platformPurpose' : 'tenantPurpose') }}
            </p>
            <ol>
              <li>
                {{ t('setupPrepare') }}
              </li>
              <li>
                {{ t('setupCallback') }}
              </li>
              <li>
                {{ t(platform ? 'setupGrant' : 'setupEnable') }}
              </li>
            </ol>
          </div>
        </template>
        <a-button type="link" size="small">
          {{ t('setupHelp') }}
        </a-button>
      </a-popover>
      <ListCreateButton v-if="can('manage')" @click="edit()">
        {{ t('add') }}
      </ListCreateButton>
    </template>
    <a-table
      :data-source="rows"
      :columns="columns"
      :loading="busy"
      row-key="id"
      :pagination="false"
      :scroll="{ x: 1310 }"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'provider'">
          {{ t(record.provider) }}
        </template>
        <template v-else-if="column.key === 'appStage'">
          <a-tag v-if="!record.primary">
            {{ t(record.migrationUntil ? 'migration' : 'draft') }}
          </a-tag>
          <template v-else>—</template>
        </template>
        <template v-else-if="column.key === 'mode'">
          {{ t(record.mode) }}
        </template>
        <template v-else-if="column.key === 'status'">
          <DictTag type="sys_common_status" :value="record.status" />
        </template>
        <template v-else-if="column.key === 'scenes'">
          {{ record.scenes.map((s: string) => t(s)).join(' / ') }}
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'edit',
              label: t('edit'),
              visible: Boolean(can('manage')),
              run: () => edit(record),
            },
            {
              key: 'grants',
              label: t('grant'),
              visible: Boolean(platform && can('grant')),
              run: () => grants(record),
            },
          ]"
        />
      </template>
    </a-table>
    <section v-if="!platform && sms && smsCan('view')" class="mt-6">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h2 class="m-0 text-base font-semibold">{{ t('smsTitle') }}</h2>
        <a-popover :title="t('smsHelp')" trigger="click" placement="bottomRight">
          <template #content>
            <ul class="auth-help auth-help-list">
              <li>
                {{
                  t('smsExpiryHint', { minutes: sms.codeExpireMinutes, attempts: sms.maxAttempts })
                }}
              </li>
              <li>
                {{ t('smsRetryHint', { seconds: sms.resendIntervalSeconds }) }}
              </li>
              <li>
                {{ t('smsLogHint') }}
              </li>
              <li>
                {{ t('smsSaveHint') }}
              </li>
            </ul>
          </template>
          <a-button type="link" size="small">
            {{ t('smsHelp') }}
          </a-button>
        </a-popover>
      </div>
      <a-form layout="vertical" :disabled="!smsCan('manage')" class="sms-form">
        <div class="sms-fields">
          <a-form-item :label="t('enabled')">
            <a-switch
              v-model:checked="sms.enabled"
              :disabled="sms.version > 0 && !smsCan('status')"
            />
          </a-form-item>
          <a-form-item :label="t('allowRegistration')">
            <a-switch v-model:checked="sms.allowRegistration" />
          </a-form-item>
          <a-form-item :label="t('template')" :tooltip="t('smsTemplateHint')">
            <a-select
              v-if="templateSearch.hasOptions.value"
              v-model:value="selectedTemplateId"
              allow-clear
              :filter-option="false"
              :loading="templateSearch.loading.value"
              :options="templates"
              show-search
              @search="templateSearch.search"
            />
            <a-input v-else v-model:value="selectedTemplateId" :placeholder="t('templateId')" />
          </a-form-item>
          <a-form-item :label="t('prefixes')">
            <a-input v-model:value="prefixes" />
          </a-form-item>
        </div>
        <div class="sms-limits">
          <a-form-item :label="t('codeExpireMinutes')" :tooltip="t('codeExpireMinutesHint')">
            <a-input-number
              v-model:value="sms.codeExpireMinutes"
              :min="1"
              :max="30"
              :precision="0"
            />
          </a-form-item>
          <a-form-item :label="t('maxAttempts')" :tooltip="t('maxAttemptsHint')">
            <a-input-number v-model:value="sms.maxAttempts" :min="1" :max="10" :precision="0" />
          </a-form-item>
          <a-form-item
            :label="t('resendIntervalSeconds')"
            :tooltip="t('resendIntervalSecondsHint')"
          >
            <a-input-number
              v-model:value="sms.resendIntervalSeconds"
              :min="30"
              :max="300"
              :precision="0"
            />
          </a-form-item>
        </div>
        <div class="sms-limits">
          <a-form-item :label="t('hourLimit')">
            <a-input-number v-model:value="sms.hourLimit" :min="1" :max="20" />
          </a-form-item>
          <a-form-item :label="t('dayLimit')">
            <a-input-number v-model:value="sms.dayLimit" :min="1" :max="100" />
          </a-form-item>
          <a-form-item :label="t('tenantLimit')">
            <a-input-number v-model:value="sms.tenantDayLimit" :min="1" :max="100000" />
          </a-form-item>
        </div>
        <div v-if="smsCan('manage')" class="sms-actions">
          <a-button type="primary" :loading="busy" @click="saveSMS">
            {{ t('save') }}
          </a-button>
        </div>
      </a-form>
    </section>
    <section v-if="!platform && health" class="mt-6">
      <div
        class="flex flex-wrap items-center justify-between gap-2"
        :class="{ 'mb-3': hasHealthIssues }"
      >
        <h2 class="m-0 text-base font-semibold">{{ t('health') }}</h2>
        <div class="health-actions">
          <span v-if="!hasHealthIssues" class="health-ok">
            {{ t('healthOk') }}
          </span>
          <a-popover :title="t('healthHelp')" trigger="click" placement="bottomRight">
            <template #content>
              <p class="auth-help">
                {{ t('revokeHint') }}
              </p>
            </template>
            <a-button type="link" size="small">
              {{ t('healthHelp') }}
            </a-button>
          </a-popover>
        </div>
      </div>
      <div v-if="health.failedRevocations.length" class="revoke-tasks">
        <p class="revoke-title">
          {{ t('failedRevocations') }} ({{ health.failedRevocations.length }})
        </p>
        <div v-for="task in health.failedRevocations" :key="task.id" class="revoke-task">
          <span> {{ task.id }} · {{ t('attempts') }}: {{ task.attempts }} · {{ task.error }} </span>
          <a-button v-if="can('manage')" @click="retryRevoke(task.id)">
            {{ t('retry') }}
          </a-button>
        </div>
      </div>
    </section>
    <FormDrawer
      v-model:open="open"
      :title="form.id ? t('edit') : t('add')"
      :confirm-loading="busy"
      @ok="save"
      icon="lucide:shield-check"
      @after-close="form = {}"
    >
      <a-form layout="vertical" autocomplete="off">
        <FormSection :title="$t('formLayout.basic')" icon="lucide:user-round">
          <a-form-item
            :label="t('provider')"
            :extra="
              form.provider === 'qq'
                ? t('qqHint')
                : form.provider === 'alipay'
                  ? t('alipayHint')
                  : undefined
            "
          >
            <a-select
              v-model:value="form.provider"
              :disabled="!!form.id"
              :options="providers.map((value) => ({ value, label: t(value) }))"
            />
          </a-form-item>
          <a-form-item v-if="platform" :label="t('name')">
            <a-input v-model:value="form.name" :maxlength="100" />
          </a-form-item>
          <a-form-item v-if="!platform" :label="t('mode')">
            <a-select
              v-model:value="form.mode"
              :disabled="!!form.id"
              :options="['custom', 'platform'].map((value) => ({ value, label: t(value) }))"
            />
          </a-form-item>
        </FormSection>
        <FormSection :title="$t('formLayout.connection')" icon="lucide:key-round">
          <a-form-item v-if="!platform && form.mode === 'platform'" :label="t('platformApp')">
            <a-select
              v-model:value="form.platformAppId"
              :options="applicableApps"
              :disabled="!!form.id"
            />
          </a-form-item>
          <template v-else>
            <a-form-item label="Client ID / App ID" :tooltip="t('identityHint')">
              <a-input v-model:value="form.clientId" :disabled="!!form.id" autocomplete="off" />
            </a-form-item>
            <a-form-item
              v-if="form.provider !== 'alipay' && form.provider !== 'apple'"
              label="Client Secret / App Secret"
              :tooltip="t('secretHint')"
              :extra="form.id ? t('keepSecretHint') : undefined"
            >
              <a-input-password v-model:value="form.clientSecret" autocomplete="new-password" />
            </a-form-item>
            <template v-if="form.provider === 'apple'">
              <a-form-item :label="t('primaryAppId')">
                <a-input v-model:value="form.primaryAppId" :disabled="!!form.id" />
              </a-form-item>
              <a-form-item label="Team ID">
                <a-input v-model:value="form.teamId" :disabled="!!form.id" />
              </a-form-item>
              <a-form-item label="Key ID">
                <a-input v-model:value="form.keyId" />
              </a-form-item>
            </template>
            <a-form-item
              class="field-wide"
              v-if="form.provider === 'apple' || form.provider === 'alipay'"
              :label="t('privateKey')"
              :tooltip="t('secretHint')"
              :extra="form.id ? t('keepSecretHint') : undefined"
            >
              <a-textarea v-model:value="form.privateKey" :rows="4" spellcheck="false" />
            </a-form-item>
            <template v-if="form.provider === 'alipay'">
              <a-form-item class="field-wide" :label="t('publicKey')">
                <a-textarea v-model:value="form.publicKey" :rows="4" spellcheck="false" />
              </a-form-item>
              <a-form-item :label="t('subjectType')">
                <a-select
                  v-model:value="form.subjectType"
                  :disabled="!!form.id"
                  :options="[
                    { value: 'open_id', label: 'open_id' },
                    { value: 'user_id', label: 'user_id' },
                  ]"
                />
              </a-form-item>
            </template>
          </template>
        </FormSection>
        <FormSection :title="$t('formLayout.settings')" icon="lucide:settings">
          <a-form-item :label="t('status')">
            <DictSelect
              v-model:value="form.status"
              :disabled="!!form.id && !can(platform ? 'disable' : 'switch')"
              type="sys_common_status"
              value-type="number"
            />
          </a-form-item>
          <template v-if="!platform">
            <a-form-item :label="t('allowRegistration')">
              <a-switch v-model:checked="form.allowRegistration" />
            </a-form-item>
            <a-form-item v-if="!form.primary" :label="t('migrationDays')">
              <a-input-number v-model:value="form.migrationDays" :min="1" :max="30" />
            </a-form-item>
          </template>
          <a-form-item class="field-wide" v-if="form.callbackUrl" :label="t('callbackUrl')">
            <a-input :value="form.callbackUrl" readonly />
          </a-form-item>
          <a-form-item class="field-wide" v-if="form.eventUrl" :label="t('eventUrl')">
            <a-input :value="form.eventUrl" readonly />
          </a-form-item>
        </FormSection>
      </a-form>
    </FormDrawer>
    <a-modal
      centered
      v-model:open="grantOpen"
      :title="t('grant')"
      :confirm-loading="busy"
      @ok="saveGrant"
    >
      <a-alert :message="t('grantHint')" type="info" class="mb-4" />
      <a-form layout="vertical">
        <a-form-item :label="t('tenant')">
          <a-select
            v-if="tenantSearch.hasOptions.value"
            v-model:value="appGrant.tenantId"
            :filter-option="false"
            :loading="tenantSearch.loading.value"
            :options="tenants"
            show-search
            @search="tenantSearch.search"
          />
          <a-input v-else v-model:value="appGrant.tenantId" />
        </a-form-item>
        <a-form-item :label="t('grantEnabled')">
          <a-switch v-model:checked="appGrant.enabled" />
        </a-form-item>
      </a-form>
    </a-modal>
  </BusinessDataView>
</template>
<style scoped>
.auth-help {
  width: min(340px, calc(100vw - 64px));
  margin: 0;
  line-height: 1.8;
}

.auth-help p {
  margin: 0 0 12px;
}

.auth-help ol,
.auth-help-list {
  padding-inline-start: 20px;
  margin: 0;
}

.auth-help ol {
  list-style: decimal;
}

.auth-help-list {
  list-style: disc;
}

.auth-help li + li {
  margin-top: 8px;
}

.sms-form {
  max-width: 800px;
}

.sms-fields,
.sms-limits {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 24px;
}

.sms-limits {
  grid-template-columns: repeat(3, minmax(0, 1fr));
  margin-top: 24px;
}

.sms-form :deep(.ant-form-item) {
  min-width: 0;
  margin-bottom: 0;
}

.sms-form :deep(.ant-input-number) {
  width: 100%;
}

.sms-actions {
  margin-top: 28px;
}

.health-actions {
  display: flex;
  gap: 16px;
  align-items: center;
}

.health-ok {
  color: hsl(var(--muted-foreground));
}

.ant-alert + .revoke-tasks {
  margin-top: 20px;
}

.revoke-title {
  margin: 0 0 12px;
  font-weight: 500;
}

.revoke-task {
  display: flex;
  gap: 16px;
  align-items: center;
  justify-content: space-between;
  padding: 12px 0;
}

.revoke-task span {
  min-width: 0;
  overflow-wrap: anywhere;
}

@media (max-width: 640px) {
  .sms-fields,
  .sms-limits {
    grid-template-columns: 1fr;
  }
}
</style>
