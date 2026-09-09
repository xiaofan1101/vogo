<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue';
import { useRoute } from 'vue-router';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import {
  getMemberAuthHealthApi,
  type MemberAuthHealth,
  retryMemberRevokeApi,
} from '#/api/member/auth';
import {
  getMemberAvailableAppsApi,
  getMemberProvidersApi,
  getMemberSMSConfigApi,
  grantMemberAppApi,
  type MemberProviderConfig,
  type MemberProviderSave,
  type MemberSMSConfig,
  saveMemberProviderApi,
  saveMemberSMSConfigApi,
} from '#/api/member/auth';
import { getSmsTemplateListApi } from '#/api/notification-center/sms';
import { getTenantListApi } from '#/api/tenant/tenant';
import { $t } from '#/locales';

defineOptions({ name: 'MemberLoginConfiguration' });
const health = ref<MemberAuthHealth>();
const hasHealthIssues = computed(
  () =>
    !!health.value &&
    (health.value.orphanCredentials > 0 || health.value.failedRevocations.length > 0),
);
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
const templates = ref<{ label: string; value: string }[]>([]);
const tenants = ref<{ label: string; value: string }[]>([]);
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
  { key: 'mode', dataIndex: 'mode', title: t('mode'), width: 140 },
  {
    key: 'callbackUrl',
    dataIndex: 'callbackUrl',
    title: t('callbackUrl'),
    width: 320,
    ellipsis: true,
  },
  { key: 'scenes', dataIndex: 'scenes', title: t('scenes'), width: 220 },
  { key: 'migrationUntil', dataIndex: 'migrationUntil', title: t('migrationUntil'), width: 180 },
  { key: 'status', title: t('status'), width: 90 },
  { key: 'action', title: t('action'), width: 180 },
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
    await saveMemberProviderApi(form.value, platform.value);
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
  const r = await getSmsTemplateListApi({ page: 1, pageSize: 100, status: 1 });
  templates.value = r.items.map((x) => ({ value: x.id, label: `${x.name} (${x.code})` }));
}
async function saveSMS() {
  if (!sms.value) return;
  busy.value = true;
  try {
    await saveMemberSMSConfigApi({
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
    const r = await getTenantListApi({ page: 1, pageSize: 100 });
    tenants.value = r.items.map((x) => ({ value: x.id, label: `${x.name} (${x.id})` }));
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
  <div class="member-auth-page">
    <a-card :title="platform ? t('platformTitle') : t('title')" :loading="busy">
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
      </template>
      <div v-if="can('manage')" class="auth-toolbar">
        <a-button type="primary" @click="edit()">
          {{ t('add') }}
        </a-button>
      </div>
      <a-table
        :data-source="rows"
        :columns="columns"
        row-key="id"
        :pagination="false"
        :scroll="{ x: 1310 }"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'provider'">
            {{ t(record.provider) }}
            <div>
              {{ record.name }}
            </div>
            <a-tag v-if="!record.primary">
              {{ t(record.migrationUntil ? 'migration' : 'draft') }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'mode'">
            {{ t(record.mode) }}
          </template>
          <template v-else-if="column.key === 'status'">
            <a-tag :color="record.status === 1 ? 'green' : 'default'">
              {{ t(record.status === 1 ? 'enabled' : 'disabled') }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'scenes'">
            {{ record.scenes.map((s: string) => t(s)).join(' / ') }}
          </template>
          <template v-else-if="column.key === 'action'">
            <a-space>
              <a-button v-if="can('manage')" @click="edit(record)">
                {{ t('edit') }}
              </a-button>
              <a-button v-if="platform && can('grant')" @click="grants(record)">
                {{ t('grant') }}
              </a-button>
            </a-space>
          </template>
        </template>
      </a-table>
    </a-card>
    <a-card v-if="!platform && sms && smsCan('view')" :title="t('smsTitle')">
      <template #extra>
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
      </template>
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
            <a-select v-if="templates.length" v-model:value="sms.templateId" :options="templates" />
            <a-input v-else v-model:value="sms.templateId" :placeholder="t('templateId')" />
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
    </a-card>
    <a-card
      v-if="!platform && health"
      :title="t('health')"
      class="auth-health"
      :body-style="hasHealthIssues ? {} : { padding: 0 }"
    >
      <template #extra>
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
      </template>
      <a-alert
        v-if="health.orphanCredentials > 0"
        type="warning"
        show-icon
        :message="`${t('orphanCredentials')}: ${health.orphanCredentials}`"
      />
      <div v-if="health.failedRevocations.length" class="revoke-tasks">
        <p class="revoke-title">
          {{ t('failedRevocations') }} ({{ health.failedRevocations.length }})
        </p>
        <div v-for="task in health.failedRevocations" :key="task.id" class="revoke-task">
          <span>
            {{ task.id }} · {{ t('attempts') }}: {{ task.attempts }} · {{ task.errorCode }}
          </span>
          <a-button v-if="can('manage')" @click="retryRevoke(task.id)">
            {{ t('retry') }}
          </a-button>
        </div>
      </div>
    </a-card>
    <a-drawer
      v-model:open="open"
      :title="t('edit')"
      width="min(560px, 100vw)"
      destroy-on-close
      @after-open-change="
        (shown: boolean) => {
          if (!shown) form = {};
        }
      "
    >
      <a-form layout="vertical" autocomplete="off">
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
            v-if="form.provider === 'apple' || form.provider === 'alipay'"
            :label="t('privateKey')"
            :tooltip="t('secretHint')"
            :extra="form.id ? t('keepSecretHint') : undefined"
          >
            <a-textarea v-model:value="form.privateKey" :rows="4" spellcheck="false" />
          </a-form-item>
          <template v-if="form.provider === 'alipay'">
            <a-form-item :label="t('publicKey')">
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
        <a-form-item :label="t('status')">
          <a-select
            v-model:value="form.status"
            :disabled="!!form.id && !can(platform ? 'disable' : 'switch')"
            :options="[
              { value: 1, label: t('enabled') },
              { value: 2, label: t('disabled') },
            ]"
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
        <a-form-item v-if="form.callbackUrl" :label="t('callbackUrl')">
          <a-input :value="form.callbackUrl" readonly />
        </a-form-item>
        <a-form-item v-if="form.eventUrl" :label="t('eventUrl')">
          <a-input :value="form.eventUrl" readonly />
        </a-form-item>
        <a-button type="primary" :loading="busy" @click="save">
          {{ t('save') }}
        </a-button>
      </a-form>
    </a-drawer>
    <a-modal v-model:open="grantOpen" :title="t('grant')" :confirm-loading="busy" @ok="saveGrant">
      <a-alert :message="t('grantHint')" type="info" class="mb-4" />
      <a-form layout="vertical">
        <a-form-item :label="t('tenant')">
          <a-select
            v-if="tenants.length"
            v-model:value="appGrant.tenantId"
            :options="tenants"
            show-search
            option-filter-prop="label"
          />
          <a-input v-else v-model:value="appGrant.tenantId" />
        </a-form-item>
        <a-form-item :label="t('grantEnabled')">
          <a-switch v-model:checked="appGrant.enabled" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
<style scoped>
.member-auth-page {
  display: flex;
  flex-direction: column;
  gap: 20px;
  min-width: 0;
  padding: 20px;
}

.auth-toolbar {
  margin-bottom: 20px;
}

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
  padding-left: 20px;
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

.revoke-tasks:not(:first-child) {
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
  .member-auth-page {
    gap: 16px;
    padding: 16px;
  }

  .sms-fields,
  .sms-limits {
    grid-template-columns: 1fr;
  }

  .auth-health :deep(.ant-card-head-wrapper) {
    flex-direction: column;
    gap: 8px;
    align-items: flex-start;
    padding: 12px 0;
  }

  .auth-health :deep(.ant-card-extra) {
    margin-inline-start: 0;
  }
}
</style>
