<script setup lang="ts">
import type { APIAppDetail, APIRegistration, APIToken } from '#/api/open-api';

import { computed, ref, watch } from 'vue';

import { useAccess } from '@vben/access';
import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import { deleteAppTokensApi, getAPIAppDetailApi, getAppTokensApi } from '#/api/open-api';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';

import TokenSecret from '../token-secret.vue';
import { appStateColor, appStateKey } from './app-state';
import AppUsage from './app-usage.vue';
import TokenDialog from './token-dialog.vue';

defineOptions({ name: 'APIAppDetail' });
const props = defineProps<{ appId: string; registrations: APIRegistration[] }>();
const emit = defineEmits<{ changed: [] }>();
const open = defineModel<boolean>('open', { default: false });
const { hasAccessByCodes } = useAccess();
const t = (key: string) => $t(`api-management.${key}`);
const canManage = computed(() => hasAccessByCodes(['open-api:app:manage']));
const app = ref<APIAppDetail>();
const tokens = ref<APIToken[]>([]);
const tokensLoading = ref(false);
const tab = ref('basic');
const dialogOpen = ref(false);
const rotating = ref<APIToken>();
const secret = ref('');
let openCount = 0;
// 管理员只能给自有应用签发、轮换 Token：开发者应用的明文只交给开发者本人。
const ownApp = computed(() => app.value?.ownerType === 'tenant');
const apiName = (code: string) =>
  props.registrations.find((api) => api.code === code)?.name || code;
const tokenColumns = computed(() => [
  { dataIndex: 'name', ellipsis: true, title: t('tokenName'), width: 180 },
  { dataIndex: 'tokenKey', title: t('tokenId'), width: 275 },
  { title: t('status'), key: 'state', width: 110 },
  { title: t('expiresAt'), key: 'expiresAt', width: 170 },
  { title: t('lastUsedAt'), key: 'lastUsedAt', width: 170 },
  { title: t('issuedBy'), key: 'issuedBy', width: 120 },
  createActionColumn(2),
]);
const stateColors: Record<string, string> = {
  active: 'green',
  disabled: 'default',
  expired: 'red',
  expiring: 'orange',
};

async function load() {
  const current = ++openCount;
  app.value = undefined;
  const detail = await getAPIAppDetailApi(props.appId);
  if (current !== openCount) return;
  app.value = detail;
  await loadTokens();
}
async function loadTokens() {
  tokensLoading.value = true;
  try {
    const { items } = await getAppTokensApi(props.appId);
    tokens.value = items;
  } finally {
    tokensLoading.value = false;
  }
}
watch(open, (visible) => {
  if (!visible) return;
  tab.value = 'basic';
  void load();
});
function issue() {
  rotating.value = undefined;
  dialogOpen.value = true;
}
function rotate(token: APIToken) {
  rotating.value = token;
  dialogOpen.value = true;
}
async function issued(token: string) {
  secret.value = token;
  await loadTokens();
  emit('changed');
}
function revoke(token: APIToken) {
  Modal.confirm({
    title: t('deleteTokenTitle'),
    content: t('revokeHelp'),
    okButtonProps: { danger: true },
    onOk: async () => {
      await deleteAppTokensApi([token.id]);
      message.success(t('saved'));
      await loadTokens();
      emit('changed');
    },
  });
}
</script>
<template>
  <a-drawer v-model:open="open" width="min(880px, 96vw)" :title="app?.name || t('details')">
    <a-spin :spinning="!app">
      <a-tabs v-if="app" v-model:active-key="tab">
        <a-tab-pane key="basic" :tab="t('basicInfo')">
          <a-descriptions :column="1" size="small" bordered>
            <a-descriptions-item :label="t('appName')">{{ app.name }}</a-descriptions-item>
            <a-descriptions-item :label="t('ownerType')">{{
              t(`owners.${app.ownerType}`)
            }}</a-descriptions-item>
            <a-descriptions-item :label="t('status')">
              <a-tag :color="appStateColor(app)">{{ t(appStateKey(app)) }}</a-tag>
            </a-descriptions-item>
            <a-descriptions-item :label="t('description')">{{
              app.description || '—'
            }}</a-descriptions-item>
            <a-descriptions-item v-if="app.ownerType === 'tenant'" :label="t('contactEmail')">
              <span dir="ltr">{{ app.contactEmail || '—' }}</span>
            </a-descriptions-item>
            <template v-if="app.developer">
              <a-descriptions-item :label="t('developer')">{{
                app.developer.displayName
              }}</a-descriptions-item>
              <a-descriptions-item :label="t('contactName')">{{
                app.developer.contactName || '—'
              }}</a-descriptions-item>
              <a-descriptions-item :label="t('contactEmail')">
                <span dir="ltr">{{ app.developer.contactEmail || '—' }}</span>
              </a-descriptions-item>
              <a-descriptions-item :label="t('website')">
                <span dir="ltr">{{ app.developer.website || '—' }}</span>
              </a-descriptions-item>
              <a-descriptions-item :label="t('developerState')">
                {{
                  t(
                    app.developer.status === 1 && app.developer.memberActive
                      ? 'developerActive'
                      : 'developerInactive',
                  )
                }}
              </a-descriptions-item>
            </template>
            <a-descriptions-item v-if="app.reviewRemark" :label="t('reviewRemark')">{{
              app.reviewRemark
            }}</a-descriptions-item>
            <a-descriptions-item :label="t('lastUsedAt')">{{
              formatDateTime(app.lastUsedAt) || '—'
            }}</a-descriptions-item>
            <a-descriptions-item :label="t('remark')">{{ app.remark || '—' }}</a-descriptions-item>
          </a-descriptions>
        </a-tab-pane>
        <a-tab-pane key="grant" :tab="t('grant')">
          <a-descriptions :column="1" size="small" bordered>
            <a-descriptions-item :label="t('grantedAPIs')">{{
              app.apiCodes.map(apiName).join(', ') || '—'
            }}</a-descriptions-item>
            <a-descriptions-item v-if="app.pendingApiCodes.length" :label="t('requestedAPIs')">
              {{ app.pendingApiCodes.map(apiName).join(', ') }}
            </a-descriptions-item>
            <a-descriptions-item :label="t('app')">{{
              app.configAppName || '—'
            }}</a-descriptions-item>
            <a-descriptions-item :label="t('environment')">{{
              app.configEnvironmentName || '—'
            }}</a-descriptions-item>
            <a-descriptions-item :label="t('namespaces')">{{
              app.namespaceScopes.join(', ') || '—'
            }}</a-descriptions-item>
            <a-descriptions-item :label="t('job')">{{ app.jobName || '—' }}</a-descriptions-item>
            <a-descriptions-item :label="t('ipAllowlist')">
              <span dir="ltr">{{ app.ipAllowlist.join(', ') || t('ipAllowlistEmpty') }}</span>
            </a-descriptions-item>
            <a-descriptions-item :label="t('rateLimitPerMinute')">{{
              app.rateLimitPerMinute
            }}</a-descriptions-item>
            <a-descriptions-item :label="t('dailyQuota')">{{
              app.dailyQuota || t('unlimited')
            }}</a-descriptions-item>
          </a-descriptions>
        </a-tab-pane>
        <a-tab-pane key="tokens" :tab="t('tokens')">
          <a-alert
            class="mb-4"
            type="info"
            show-icon
            :message="t(ownApp ? 'tokenRule' : 'developerTokenRule')"
          />
          <div v-if="canManage && ownApp" class="mb-3 flex justify-end">
            <a-button type="primary" :disabled="app.status !== 'active'" @click="issue">{{
              t('newToken')
            }}</a-button>
          </div>
          <a-table
            :columns="tokenColumns"
            :data-source="tokens"
            :loading="tokensLoading"
            row-key="id"
            :pagination="false"
            :scroll="{ x: 'max-content' }"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'tokenKey'">
                <code dir="ltr">{{ record.tokenKey }}</code>
              </template>
              <template v-else-if="column.key === 'state'">
                <a-tag :color="stateColors[record.state]">{{
                  t(`tokenStates.${record.state}`)
                }}</a-tag>
              </template>
              <template v-else-if="column.key === 'expiresAt'">{{
                formatDateTime(record.expiresAt) || t('neverExpires')
              }}</template>
              <template v-else-if="column.key === 'lastUsedAt'">{{
                formatDateTime(record.lastUsedAt) || '—'
              }}</template>
              <template v-else-if="column.key === 'issuedBy'">{{
                t(record.issuedByMember ? 'issuedByDeveloper' : 'issuedByAdmin')
              }}</template>
              <template v-else-if="column.key === 'action'">
                <a-space>
                  <a-button
                    v-if="canManage && ownApp"
                    type="link"
                    size="small"
                    @click="rotate(record as APIToken)"
                    >{{ t('rotate') }}</a-button
                  >
                  <a-button
                    v-if="canManage"
                    type="link"
                    size="small"
                    danger
                    @click="revoke(record as APIToken)"
                    >{{ t('revoke') }}</a-button
                  >
                </a-space>
              </template>
            </template>
          </a-table>
        </a-tab-pane>
        <a-tab-pane key="usage" :tab="t('usage')">
          <AppUsage
            v-if="tab === 'usage'"
            :api-name="apiName"
            :app-id="app.id"
            :app-name="app.name"
          />
        </a-tab-pane>
      </a-tabs>
    </a-spin>
    <TokenDialog v-model:open="dialogOpen" :app-id="appId" :rotate="rotating" @issued="issued" />
    <TokenSecret v-model:secret="secret" />
  </a-drawer>
</template>
