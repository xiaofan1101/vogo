<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { LoginLogApi } from '#/api/system/login-log';
import type { SecurityTarget } from '#/components/account-security/actions';

import { computed, reactive, ref, watch } from 'vue';

import { useAccess } from '@vben/access';
import { useUserStore } from '@vben/stores';
import { formatDateTime } from '@vben/utils';

import { getLoginAlertsApi } from '#/api/system/login-log';
import AccountSecurity from '#/components/account-security/index.vue';
import BusinessDataView from '#/components/business-data-view.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListQuery } from '#/composables/use-list-query';
import { formatListCount, formatListTotal } from '#/composables/use-list-total';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { getInclusiveFilterRange } from '#/utils/list-filters';

import { alertColors, alertOptions } from '../alert-reason';

defineOptions({ name: 'LoginAlerts' });

const { hasAccessByCodes } = useAccess();
const userStore = useUserStore();
const scopes = computed(() =>
  (['admin', 'member'] as const).filter(
    (key) =>
      ready.value &&
      hasAccessByCodes([
        key === 'admin' ? 'security:admin-alert:list' : 'security:member-alert:list',
      ]) &&
      canView('alertReason', key === 'admin' ? 'security:login-log' : 'member:login-log'),
  ),
);
const selected = ref<LoginLogApi.Scope>();
const scope = computed(() =>
  selected.value && scopes.value.includes(selected.value) ? selected.value : scopes.value[0],
);
const member = computed(() => scope.value === 'member');
const resource = computed(() => (member.value ? 'member:login-log' : 'security:login-log'));
const { canView, ready } = useFieldAccess(resource);
const loading = ref(false);
const result = ref<LoginLogApi.AlertPage>();
const detail = ref<LoginLogApi.Alert>();
const securityOpen = ref(false);
const target = ref<SecurityTarget>();
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const filters = reactive({
  username: '',
  ip: '',
  alertReason: undefined as LoginLogApi.Reason | undefined,
  dateRange: undefined as [string, string] | undefined,
});
const { applied, search, refresh, sorting } = useListQuery({
  filters: () => filters,
  load: loadData,
  pagination,
});
const columns = computed(() =>
  [
    {
      fixed: 'left' as const,
      dataIndex: 'username',
      ellipsis: true,
      title: $t('system.texts.account'),
      width: LIST_WIDTH.username,
    },
    { dataIndex: 'alertReason', title: $t('security.center.reason'), width: 150 },
    {
      dataIndex: 'loginTime',
      title: $t('system.texts.loginTime'),
      width: LIST_WIDTH.dateTime,
      customRender: renderDateTimeCell,
    },
    { dataIndex: 'ip', title: $t('system.texts.loginIp'), width: LIST_WIDTH.ip },
    { dataIndex: 'location', title: $t('system.texts.loginLocation'), width: 150, ellipsis: true },
    { dataIndex: 'browser', title: $t('system.texts.browser'), width: 108, ellipsis: true },
    { dataIndex: 'os', title: $t('system.texts.operatingSystem'), width: 108, ellipsis: true },
    createActionColumn(2),
  ].filter((column) => {
    if (!('dataIndex' in column)) return true;
    return canView(sourceField(column.dataIndex));
  }),
);
function sourceField(key: string) {
  if (member.value && (key === 'browser' || key === 'os')) return 'userAgent';
  if (member.value && key === 'loginTime') return 'createdAt';
  return key;
}
const stats = computed(() => [
  ...(canView('accountCount') &&
  canView('username') &&
  canView(member.value ? 'memberId' : 'userId')
    ? [{ key: 'accounts', value: result.value?.accountCount }]
    : []),
  { key: 'device', value: result.value?.deviceCount },
  { key: 'location', value: result.value?.locationCount },
  { key: 'both', value: result.value?.bothCount },
]);
async function loadData() {
  const current = scope.value;
  if (!current) return;
  const request = sorting.start();
  loading.value = true;
  try {
    const [beginTime, endTime] = getInclusiveFilterRange(applied.value.dateRange) ?? [];
    const data = await getLoginAlertsApi(current, {
      username: applied.value.username || undefined,
      ip: applied.value.ip || undefined,
      alertReason: applied.value.alertReason,
      beginTime,
      endTime,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    if (request.accept() && current === scope.value) {
      result.value = data;
      pagination.total = data.total;
    }
  } finally {
    if (request.finish()) loading.value = false;
  }
}
function reset() {
  Object.assign(filters, { username: '', ip: '', dateRange: undefined, alertReason: undefined });
  void search();
}
watch(
  scope,
  () => {
    sorting.reset(true);
    result.value = undefined;
    detail.value = undefined;
    securityOpen.value = false;
    target.value = undefined;
    pagination.total = 0;
    reset();
  },
  { immediate: true },
);
function showTotal(total: number) {
  const page = result.value;
  if (!page?.totalCapped) return formatListTotal(total);
  return $t('page.list.totalExact', {
    cap: formatListCount(total),
    total: formatListCount(page.deviceCount + page.locationCount + page.bothCount),
  });
}
function changePage(page: TablePaginationConfig) {
  pagination.current = page.current ?? 1;
  pagination.pageSize = page.pageSize ?? 10;
  void loadData();
}
function actions(row: LoginLogApi.Alert) {
  const code = member.value ? 'member:tenant-member:security' : 'system:user:security';
  return [
    {
      key: 'details',
      label: $t('system.texts.details'),
      run: () => {
        detail.value = row;
      },
    },
    {
      key: 'security',
      visible: Boolean(row.accountId && row.username),
      access: code,
      label: $t('security.title'),
      run: () => {
        target.value = { id: row.accountId, username: row.username, fromLoginLog: true };
        securityOpen.value = true;
      },
    },
  ];
}
function label(reason: LoginLogApi.Reason) {
  return $t(`security.center.${reason}`);
}
</script>

<template>
  <a-spin v-if="!ready" class="block py-12 text-center" />
  <BusinessDataView v-else-if="scope" :title="$t('navigation.LoginAlerts')">
    <template #extra>
      <a-radio-group
        v-if="scopes.length > 1"
        :value="scope"
        @update:value="selected = $event"
        button-style="solid"
      >
        <a-radio-button v-for="key in scopes" :key="key" :value="key">{{
          $t(key === 'admin' ? 'security.center.admins' : 'security.center.members')
        }}</a-radio-button>
      </a-radio-group>
      <span v-else>{{ $t(member ? 'security.center.members' : 'security.center.admins') }}</span>
    </template>
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item data-field-query data-field="username" :label="$t('system.texts.account')"
          ><a-input
            v-model:value="filters.username"
            allow-clear
            :placeholder="$t('system.texts.enterAUserName')"
        /></a-form-item>
        <a-form-item data-field-query data-field="ip" :label="$t('system.texts.loginIp')"
          ><a-input
            v-model:value="filters.ip"
            allow-clear
            :placeholder="$t('system.texts.enterALoginIp')"
        /></a-form-item>
        <a-form-item data-field-query data-field="alertReason" :label="$t('security.center.reason')"
          ><a-select
            v-model:value="filters.alertReason"
            :options="alertOptions()"
            :style="{ width: '170px' }"
            allow-clear
            :placeholder="$t('system.texts.select')"
        /></a-form-item>
        <a-form-item
          data-field-query
          :data-field="sourceField('loginTime')"
          :label="$t('system.texts.loginTime')"
          ><HistoryRangePicker v-model:value="filters.dateRange"
        /></a-form-item>
        <a-form-item
          ><ListSearchActions :loading="loading" @refresh="refresh" @reset="reset"
        /></a-form-item>
      </a-form>
    </template>
    <div
      class="mb-4 grid grid-cols-2 gap-3"
      :class="stats.length === 4 ? 'lg:grid-cols-4' : 'lg:grid-cols-3'"
    >
      <div v-for="stat in stats" :key="stat.key" class="rounded-lg border px-4 py-3">
        <div class="text-sm text-muted-foreground">{{ $t(`security.center.${stat.key}`) }}</div>
        <div class="mt-1 text-xl font-semibold tabular-nums">{{ stat.value ?? '—' }}</div>
      </div>
    </div>
    <a-table
      :key="scope"
      row-key="id"
      :columns="columns"
      :loading="loading"
      :data-source="result?.items ?? []"
      :scroll="{ x: 'max-content' }"
      :pagination="{ ...pagination, showSizeChanger: true, showTotal }"
      @change="changePage"
    >
      <template #bodyCell="{ column, record }">
        <a-tag
          v-if="column.dataIndex === 'alertReason' && record.alertReason"
          class="max-w-full truncate align-middle"
          :title="label(record.alertReason)"
          :color="alertColors[record.alertReason as LoginLogApi.Reason]"
          >{{ label(record.alertReason) }}</a-tag
        >
        <span v-else-if="column.dataIndex === 'ip'" dir="ltr">{{ record.ip }}</span>
        <TableRowActions v-else-if="column.key === 'action'" :items="actions(record)" />
      </template>
    </a-table>
    <a-drawer
      :open="!!detail"
      :title="$t('navigation.LoginAlerts')"
      width="min(480px, 100vw)"
      @close="detail = undefined"
    >
      <a-descriptions v-if="detail" :column="1" bordered size="small">
        <a-descriptions-item v-if="detail.username" :label="$t('system.texts.account')">{{
          detail.username
        }}</a-descriptions-item>
        <a-descriptions-item v-if="detail.alertReason" :label="$t('security.center.reason')">{{
          label(detail.alertReason)
        }}</a-descriptions-item>
        <a-descriptions-item v-if="detail.loginTime" :label="$t('system.texts.loginTime')">{{
          formatDateTime(detail.loginTime)
        }}</a-descriptions-item>
        <a-descriptions-item v-if="detail.ip" :label="$t('system.texts.loginIp')"
          ><span dir="ltr">{{ detail.ip }}</span></a-descriptions-item
        >
        <a-descriptions-item v-if="detail.location" :label="$t('system.texts.loginLocation')">{{
          detail.location
        }}</a-descriptions-item>
        <a-descriptions-item v-if="detail.browser" :label="$t('system.texts.browser')">{{
          detail.browser
        }}</a-descriptions-item>
        <a-descriptions-item v-if="detail.os" :label="$t('system.texts.operatingSystem')">{{
          detail.os
        }}</a-descriptions-item>
      </a-descriptions>
    </a-drawer>
    <AccountSecurity
      :key="scope"
      v-model:open="securityOpen"
      :member="member"
      :record="target"
      :self-id="member ? undefined : userStore.userInfo?.userId"
      @success="refresh"
    />
  </BusinessDataView>
  <a-result v-else status="403" :title="$t('monitor-dashboard.noPermission')" />
</template>
