<script lang="ts" setup>
import { computed, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { getTenantDetailApi, setTenantStatusApi, type TenantApi } from '#/api/tenant/tenant';
import { $t } from '#/locales';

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

const statusMap = computed<Record<number, { color: string; text: string }>>(() => ({
  1: { color: 'green', text: $t('tenant.common.enabled') },
  2: { color: 'red', text: $t('tenant.common.disabled') },
  3: { color: 'orange', text: $t('tenant.status.expired') },
  4: { color: 'gold', text: $t('tenant.status.grace') },
}));

/** Calculate the number of remaining days. */
const remainingDays = computed(() => {
  if (!detail.value?.expireAt) return 0;
  return Math.ceil((new Date(detail.value.expireAt).getTime() - Date.now()) / 86_400_000);
});

/** Map quota keys to localized labels. */
const quotaLabelMap = computed<Record<string, string>>(() => ({
  max_storage: $t('tenant.detail.storageQuota'),
  max_users: $t('tenant.detail.userQuota'),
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

/** Get the localized theme mode label. */
const darkModeLabel = computed(() => {
  const mode = detail.value?.theme?.darkMode;
  if (mode === 'dark') return $t('tenant.theme.dark');
  if (mode === 'light') return $t('tenant.theme.light');
  return $t('tenant.theme.auto');
});

async function loadDetail() {
  if (!props.tenantId) return;
  loading.value = true;
  try {
    detail.value = await getTenantDetailApi(props.tenantId);
  } finally {
    loading.value = false;
  }
}

function handleEdit() {
  if (detail.value) {
    open.value = false;
    emit('edit', detail.value);
  }
}

async function handleToggleStatus() {
  if (!detail.value) return;
  const newStatus = detail.value.status === 1 ? 2 : 1;
  const label = newStatus === 1 ? $t('tenant.common.enabled') : $t('tenant.common.disabled');
  try {
    await setTenantStatusApi(detail.value.id, newStatus);
    detail.value.status = newStatus;
    message.success($t('tenant.common.statusChangeSuccess', { status: label }));
    emit('statusChange');
  } catch {
    // Keep the current state when the request fails.
  }
}

watch(open, (val) => {
  if (val) {
    loadDetail();
  }
});
</script>

<template>
  <a-modal v-model:open="open" :footer="null" :width="900" :title="$t('tenant.detail.title')">
    <a-spin :spinning="loading">
      <template v-if="detail">
        <!-- Header information -->
        <div class="mb-4 flex items-center justify-between">
          <div class="flex items-center gap-3">
            <span class="text-xl font-medium">{{ detail.name }}</span>
            <span class="font-mono text-sm text-gray-400">{{ detail.id }}</span>
            <a-tag :color="statusMap[detail.status]?.color">
              {{ statusMap[detail.status]?.text }}
            </a-tag>
          </div>
          <div class="flex gap-2">
            <a-button v-access:code="'tenant:edit'" size="small" type="primary" @click="handleEdit">
              {{ $t('tenant.common.edit') }}
            </a-button>
            <a-button
              v-access:code="'tenant:status'"
              :danger="detail.status === 1"
              size="small"
              @click="handleToggleStatus"
            >
              {{ detail.status === 1 ? $t('tenant.common.disabled') : $t('tenant.common.enabled') }}
            </a-button>
          </div>
        </div>

        <!-- Basic information cards -->
        <a-row :gutter="16" class="mb-4">
          <a-col :span="6">
            <a-card size="small">
              <div class="text-xs text-gray-400">{{ $t('tenant.detail.packageMode') }}</div>
              <div class="mt-1 font-medium">{{ detail.packageName }}</div>
              <a-tag :color="detail.schemaMode === 'shared' ? 'blue' : 'orange'" class="mt-1">
                {{
                  detail.schemaMode === 'shared'
                    ? $t('tenant.schema.shared')
                    : $t('tenant.schema.isolated')
                }}
              </a-tag>
            </a-card>
          </a-col>
          <a-col :span="6">
            <a-card size="small">
              <div class="text-xs text-gray-400">{{ $t('tenant.list.expireAt') }}</div>
              <div class="mt-1 font-medium">{{ detail.expireAt }}</div>
              <div class="mt-1 text-xs">
                <span v-if="remainingDays < 0" class="text-red-500">
                  {{ $t('tenant.detail.daysExpired', { days: Math.abs(remainingDays) }) }}
                </span>
                <span v-else-if="remainingDays <= 7" class="text-orange-500">
                  {{ $t('tenant.detail.daysRemaining', { days: remainingDays }) }}
                </span>
                <span v-else class="text-green-600">{{
                  $t('tenant.detail.daysRemaining', { days: remainingDays })
                }}</span>
              </div>
            </a-card>
          </a-col>
          <a-col :span="6">
            <a-card size="small">
              <div class="text-xs text-gray-400">{{ $t('tenant.detail.contact') }}</div>
              <div class="mt-1 font-medium">{{ detail.contactName }}</div>
              <div class="mt-1 text-xs text-gray-500">{{ detail.contactPhone || '\u2014' }}</div>
            </a-card>
          </a-col>
          <a-col :span="6">
            <a-card size="small">
              <div class="text-xs text-gray-400">{{ $t('tenant.detail.domain') }}</div>
              <div class="mt-1 font-medium">{{ detail.domain || '\u2014' }}</div>
              <div class="mt-1 text-xs text-gray-500">{{ detail.createdAt }}</div>
            </a-card>
          </a-col>
        </a-row>

        <!-- Quota progress -->
        <a-row v-if="detail.quotas?.length" :gutter="16" class="mb-4">
          <a-col v-for="quota in detail.quotas" :key="quota.key" :span="8">
            <a-card size="small">
              <div class="flex items-center justify-between">
                <div class="text-xs text-gray-400">{{ quotaLabelMap[quota.key] || quota.key }}</div>
                <a-tag v-if="quota.warnLevel" color="orange">
{{
                  $t('tenant.detail.quotaReached', { percent: quota.warnLevel })
                }}
</a-tag>
              </div>
              <div class="mt-2">
                <template v-if="getQuotaLimit(quota) === 0">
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
                    {{ getQuotaText(quota) }}（{{ getQuotaPercent(quota) }}%）
                  </div>
                </template>
              </div>
            </a-card>
          </a-col>
        </a-row>

        <!-- Lower two-column section -->
        <a-row :gutter="16">
          <a-col :span="12">
            <a-card size="small" :title="$t('tenant.detail.themeConfig')">
              <div class="flex items-center gap-3">
                <span class="text-xs text-gray-400">{{ $t('tenant.detail.themeColor') }}</span>
                <div
                  :style="{
                    backgroundColor: detail.theme?.primaryColor || '#1677ff',
                    borderRadius: '4px',
                    height: '20px',
                    width: '20px',
                  }"
                ></div>
                <span class="font-mono text-xs">{{ detail.theme?.primaryColor || '#1677ff' }}</span>
              </div>
              <div class="mt-2 flex items-center gap-3">
                <span class="text-xs text-gray-400">{{ $t('tenant.detail.themeMode') }}</span>
                <span class="text-xs">{{ darkModeLabel }}</span>
              </div>
              <div v-if="detail.logo" class="mt-2 flex items-center gap-3">
                <span class="text-xs text-gray-400">Logo：</span>
                <span class="break-all text-xs">{{ detail.logo }}</span>
              </div>
            </a-card>
          </a-col>
          <a-col :span="12">
            <a-card size="small" :title="$t('tenant.detail.recentActivity')">
              <a-empty :description="$t('tenant.detail.noActivity')" />
            </a-card>
          </a-col>
        </a-row>
      </template>
    </a-spin>
  </a-modal>
</template>
