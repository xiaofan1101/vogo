<script lang="ts" setup>
import type { OperLogApi } from '#/api/system/oper-log';
import type { TenantApi } from '#/api/tenant/tenant';

import { computed, ref, watch } from 'vue';

import { useAccess } from '@vben/access';
import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import { getTenantActivitiesApi } from '#/api/system/oper-log';
import {
  getTenantDetailApi,
  setTenantStatusApi,
  TENANT_RATE_LIMIT_SCALE,
} from '#/api/tenant/tenant';
import { $t } from '#/locales';
import { interfaceNow, parseInterfaceTime } from '#/utils/interface-time';
import { labelValue, withNote } from '#/utils/list-text';

defineOptions({ name: 'TenantDetail' });

const props = defineProps<{
  tenantId?: string;
}>();

const emit = defineEmits<{
  edit: [record: TenantApi.Detail];
  statusChange: [];
}>();

const open = defineModel<boolean>('open', { default: false });

const loading = ref(false);
const detail = ref<TenantApi.Detail>();
const activitiesLoading = ref(false);
const activities = ref<OperLogApi.TenantActivity[]>([]);

const { hasAccessByCodes } = useAccess();
/** 最近操作取自操作日志，与操作日志页同一个权限。 */
const canViewActivities = computed(() => hasAccessByCodes(['security:oper-log:list']));

/** 操作对象类型和动作 → 文字键；新出现、还没有文字的动作原样显示编码。 */
const ACTIVITY_LABEL_KEYS: Record<string, string> = {
  'tenant:archive': 'archive',
  'tenant:cancel': 'cancelProvision',
  'tenant:create': 'create',
  'tenant:delete': 'delete',
  'tenant:maintenance': 'maintenance',
  'tenant:update': 'update',
  'tenant:quota': 'quota',
  'tenant:renew': 'renew',
  'tenant:retry': 'retryProvision',
  'tenant:reset-admin-password': 'resetAdminPassword',
  'tenant:status': 'status',
  'tenant_backup:create': 'memberProfileRestore',
  'tenant_backup:download': 'backupDownload',
  'tenant_backup:export': 'backupExport',
  'tenant_backup:restore': 'backupRestore',
};

function activityLabel(item: OperLogApi.TenantActivity) {
  const key = ACTIVITY_LABEL_KEYS[`${item.targetType}:${item.action}`];
  return key ? $t(`tenant.detail.activityActions.${key}`) : `${item.targetType}.${item.action}`;
}

const statusMap = computed<Record<number, { color: string; text: string }>>(() => ({
  1: { color: 'green', text: $t('tenant.common.enabled') },
  2: { color: 'red', text: $t('tenant.common.disabled') },
  3: { color: 'orange', text: $t('tenant.status.expired') },
}));

const EMPTY = '\u2014';

/** Remaining days until expiry; undefined when the tenant never expires. */
// 能不能手动启停：和后端同一条规则，平台租户不行，只能在启用、停用之间切换，已过期的租户要先续费。
const canSwitchStatus = computed(
  () =>
    !!detail.value &&
    detail.value.id !== 'default' &&
    [1, 2].includes(detail.value.status) &&
    (remainingDays.value === undefined || remainingDays.value > 0),
);
const remainingDays = computed(() => {
  if (!detail.value?.expireAt) return undefined;
  // 后端返回 UTC 的 RFC 3339，dayjs 按其中的偏移读出时刻。
  return Math.ceil(parseInterfaceTime(detail.value.expireAt).diff(interfaceNow()) / 86_400_000);
});

function expiryHint(days: number | undefined) {
  if (days === undefined) return { hint: '', hintClass: '' };
  if (days < 0) {
    return {
      hint: $t('tenant.detail.daysExpired', { days: Math.abs(days) }),
      hintClass: 'text-red-500',
    };
  }
  return {
    hint: $t('tenant.detail.daysRemaining', { days }),
    hintClass: days <= 7 ? 'text-orange-500' : 'text-green-600',
  };
}

interface BasicItem {
  hint?: string;
  hintClass?: string;
  key: string;
  label: string;
  value: string;
}

/** First-row cards. Empty values show a dash so every card keeps the same layout. */
const basicItems = computed<BasicItem[]>(() => {
  const value = detail.value;
  if (!value) return [];
  return [
    { key: 'package', label: $t('tenant.common.package'), value: value.packageName || EMPTY },
    {
      key: 'expireAt',
      label: $t('tenant.list.expireAt'),
      value: value.expireAt ? formatDateTime(value.expireAt) : $t('tenant.detail.noExpiry'),
      ...expiryHint(remainingDays.value),
    },
    {
      key: 'contact',
      label: $t('tenant.detail.contact'),
      value: value.contactName || EMPTY,
      hint: value.contactPhone,
      hintClass: 'text-gray-500',
    },
    { key: 'domain', label: $t('tenant.detail.domain'), value: value.domain || EMPTY },
  ];
});

/** Map quota keys to localized labels. */
const quotaLabelMap = computed<Record<string, string>>(() => ({
  max_storage: $t('tenant.detail.storageQuota'),
  max_users: $t('tenant.detail.userQuota'),
  [TENANT_RATE_LIMIT_SCALE.key]: $t('tenant.detail.rateLimitScale'),
}));

/** Get the effective quota limit. */
function getQuotaLimit(q: TenantApi.QuotaInfo): number {
  return q.limit ?? q.overrideValue ?? q.packageValue;
}

/** Calculate quota usage percentage. */
function getQuotaPercent(q: TenantApi.QuotaInfo): number {
  if (typeof q.percent === 'number') return q.percent;
  const limit = getQuotaLimit(q);
  if (limit === 0) return 0;
  return Math.round((q.currentUsage / limit) * 100);
}

/** Get the quota progress color. */
function getQuotaColor(q: TenantApi.QuotaInfo): string {
  const pct = getQuotaPercent(q);
  if (pct >= 90) return '#f5222d';
  if (pct >= 70) return '#fa8c16';
  return '#52c41a';
}

/** Format quota usage text. */
function getQuotaText(q: TenantApi.QuotaInfo): string {
  const limit = getQuotaLimit(q);
  if (limit === 0) return `${q.currentUsage} / ${$t('tenant.common.unlimited')}`;
  return `${q.currentUsage} / ${limit}`;
}

async function loadDetail() {
  if (!props.tenantId) return;
  loading.value = true;
  try {
    detail.value = await getTenantDetailApi(props.tenantId);
  } finally {
    loading.value = false;
  }
}

// 最近操作单独加载：取不到时只是这一块为空，不影响详情；失败原因由请求层提示。
async function loadActivities() {
  if (!props.tenantId || !canViewActivities.value) return;
  activitiesLoading.value = true;
  try {
    const result = await getTenantActivitiesApi(props.tenantId);
    activities.value = result.items;
  } catch {
    activities.value = [];
  } finally {
    activitiesLoading.value = false;
  }
}

function handleEdit() {
  if (detail.value) {
    open.value = false;
    emit('edit', detail.value);
  }
}

/** 停用会让整个租户的后台、官网和开放接口都不能访问，先确认；启用直接生效。 */
function handleToggleStatus() {
  if (!detail.value) return;
  if (detail.value.status !== 1) {
    void changeStatus(1);
    return;
  }
  Modal.confirm({
    content: $t('tenant.list.disableConfirm', { name: detail.value.name }),
    okButtonProps: { danger: true },
    title: $t('tenant.common.disabled'),
    onOk: () => changeStatus(2),
  });
}

async function changeStatus(newStatus: number) {
  if (!detail.value) return;
  const label = newStatus === 1 ? $t('tenant.common.enabled') : $t('tenant.common.disabled');
  try {
    await setTenantStatusApi(detail.value.id, newStatus);
    detail.value.status = newStatus;
    message.success($t('tenant.common.statusChangeSuccess', { status: label }));
    emit('statusChange');
    // 启停会记一条审计，刷新后马上能在最近操作里看到。
    void loadActivities();
  } catch {
    // Keep the current state when the request fails.
  }
}

watch(open, (val) => {
  if (val) {
    activities.value = [];
    loadDetail();
    loadActivities();
  }
});
</script>

<template>
  <a-modal v-model:open="open" :footer="null" :width="900" :title="$t('tenant.detail.title')">
    <a-spin :spinning="loading">
      <template v-if="detail">
        <!-- Header information -->
        <div class="mb-4 flex items-start justify-between gap-3">
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-3">
              <span class="text-xl font-medium">{{ detail.name }}</span>
              <span class="font-mono text-sm text-gray-400">{{ detail.id }}</span>
              <a-tag :color="statusMap[detail.status]?.color">
                {{ statusMap[detail.status]?.text }}
              </a-tag>
            </div>
            <div class="mt-1 text-xs text-gray-500">
              {{
                labelValue($t('tenant.common.createdAt'), formatDateTime(detail.createdAt) || EMPTY)
              }}
            </div>
          </div>
          <div class="flex flex-none gap-2">
            <a-button v-access:code="'tenant:edit'" size="small" type="primary" @click="handleEdit">
              {{ $t('tenant.common.edit') }}
            </a-button>
            <a-button
              v-if="canSwitchStatus"
              v-access:code="'tenant:status'"
              :danger="detail.status === 1"
              size="small"
              @click="handleToggleStatus"
            >
              {{ detail.status === 1 ? $t('tenant.common.disabled') : $t('tenant.common.enabled') }}
            </a-button>
          </div>
        </div>

        <!-- Basic information cards: same height, one value line each, optional hint line below. -->
        <a-row :gutter="[16, 16]" class="mb-4">
          <a-col v-for="item in basicItems" :key="item.key" :sm="6" :xs="12">
            <a-card class="h-full" size="small">
              <div class="text-xs text-gray-400">{{ item.label }}</div>
              <div class="mt-1 truncate font-medium" :title="item.value">{{ item.value }}</div>
              <div v-if="item.hint" class="mt-1 text-xs" :class="item.hintClass">
                {{ item.hint }}
              </div>
            </a-card>
          </a-col>
        </a-row>

        <!-- Quota progress -->
        <a-row v-if="detail.quotas?.length" :gutter="[16, 16]" class="mb-4">
          <a-col v-for="quota in detail.quotas" :key="quota.key" :sm="8" :xs="24">
            <a-card class="h-full" size="small">
              <div class="flex items-center justify-between">
                <div class="text-xs text-gray-400">{{ quotaLabelMap[quota.key] || quota.key }}</div>
                <a-tag v-if="quota.warnLevel" color="orange">
                  {{ $t('tenant.detail.quotaReached', { percent: quota.warnLevel }) }}
                </a-tag>
              </div>
              <div class="mt-2">
                <template v-if="quota.key === TENANT_RATE_LIMIT_SCALE.key">
                  <div class="text-lg font-medium">
                    {{ $t('tenant.detail.rateLimitScaleValue', { scale: getQuotaLimit(quota) }) }}
                  </div>
                </template>
                <template v-else-if="getQuotaLimit(quota) === 0">
                  <div class="text-lg font-medium">
                    {{ quota.currentUsage }} / {{ $t('tenant.common.unlimited') }}
                  </div>
                </template>
                <template v-else>
                  <a-progress
                    :percent="getQuotaPercent(quota)"
                    :stroke-color="getQuotaColor(quota)"
                    size="small"
                  />
                  <div class="mt-1 text-xs text-gray-500">
                    {{ withNote(getQuotaText(quota), `${getQuotaPercent(quota)}%`) }}
                  </div>
                </template>
              </div>
            </a-card>
          </a-col>
        </a-row>

        <!-- Recent platform activity on this tenant: operation logs that changed it, shown only to log viewers. -->
        <a-card v-if="canViewActivities" size="small" :title="$t('tenant.detail.recentActivity')">
          <a-spin :spinning="activitiesLoading">
            <a-timeline v-if="activities.length > 0" class="tenant-activities">
              <a-timeline-item v-for="item in activities" :key="item.id">
                <div data-test="tenant-activity">
                  <div class="flex flex-wrap items-baseline justify-between gap-x-4">
                    <span class="font-medium">{{ activityLabel(item) }}</span>
                    <span class="text-xs text-gray-500">{{ formatDateTime(item.createdAt) }}</span>
                  </div>
                  <div class="mt-0.5 text-xs text-gray-500">
                    {{ labelValue($t('tenant.detail.operator'), item.username || EMPTY) }}
                  </div>
                </div>
              </a-timeline-item>
            </a-timeline>
            <a-empty v-else :description="$t('tenant.detail.noActivity')" />
          </a-spin>
        </a-card>
      </template>
    </a-spin>
  </a-modal>
</template>

<style scoped>
/* 时间线最后一条不再留出连线的位置，卡片底部和其他卡片一样只留内边距。 */
.tenant-activities {
  margin-bottom: 0;
}

.tenant-activities :deep(.ant-timeline-item-last) {
  padding-bottom: 0;
}

.tenant-activities :deep(.ant-timeline-item-last > .ant-timeline-item-content) {
  min-height: 0;
}
</style>
