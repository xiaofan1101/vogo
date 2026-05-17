<script lang="ts" setup>
import { computed, ref, watch } from "vue";

import { message } from "ant-design-vue";

import { getTenantDetailApi, setTenantStatusApi, type TenantApi } from "#/api/tenant/tenant";

defineOptions({ name: "TenantDetail" });

const props = defineProps<{
  tenantId?: string;
}>();

const emit = defineEmits<{
  edit: [record: TenantApi.Detail];
  statusChange: [];
}>();

const open = defineModel<boolean>("open", { default: false });

const loading = ref(false);
const detail = ref<TenantApi.Detail>();

const statusMap: Record<number, { color: string; text: string }> = {
  1: { color: "green", text: "启用" },
  2: { color: "red", text: "停用" },
  3: { color: "orange", text: "已过期" },
  4: { color: "gold", text: "宽限期" },
};

/** 计算剩余天数 */
const remainingDays = computed(() => {
  if (!detail.value?.expireAt) return 0;
  return Math.ceil((new Date(detail.value.expireAt).getTime() - Date.now()) / 86_400_000);
});

/** 配额名称映射 */
const quotaLabelMap: Record<string, string> = {
  max_apps: "应用数",
  max_storage: "存储(MB)",
  max_users: "用户数",
};

/** 获取配额生效值 */
function getQuotaLimit(q: TenantApi.QuotaInfo): number {
  return q.limit ?? q.overrideValue ?? q.packageValue;
}

/** 计算配额百分比 */
function getQuotaPercent(q: TenantApi.QuotaInfo): number {
  if (typeof q.percent === "number") return q.percent;
  const limit = getQuotaLimit(q);
  if (limit === 0) return 0;
  return Math.round((q.currentUsage / limit) * 100);
}

/** 配额进度条颜色 */
function getQuotaColor(q: TenantApi.QuotaInfo): string {
  const pct = getQuotaPercent(q);
  if (pct >= 90) return "#f5222d";
  if (pct >= 70) return "#fa8c16";
  return "#52c41a";
}

/** 配额文案 */
function getQuotaText(q: TenantApi.QuotaInfo): string {
  const limit = getQuotaLimit(q);
  if (limit === 0) return `${q.currentUsage} / 不限`;
  return `${q.currentUsage} / ${limit}`;
}

/** 暗色模式文案 */
const darkModeLabel = computed(() => {
  const mode = detail.value?.theme?.darkMode;
  if (mode === "dark") return "深色";
  if (mode === "light") return "浅色";
  return "自动";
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
    emit("edit", detail.value);
  }
}

async function handleToggleStatus() {
  if (!detail.value) return;
  const newStatus = detail.value.status === 1 ? 2 : 1;
  const label = newStatus === 1 ? "启用" : "停用";
  try {
    await setTenantStatusApi(detail.value.id, newStatus);
    detail.value.status = newStatus;
    message.success(`${label}成功`);
    emit("statusChange");
  } catch {
    // 忽略
  }
}

watch(open, (val) => {
  if (val) {
    loadDetail();
  }
});
</script>

<template>
  <a-modal v-model:open="open" :footer="null" :width="900" title="租户详情">
    <a-spin :spinning="loading">
      <template v-if="detail">
        <!-- 顶部信息 -->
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
              编辑
            </a-button>
            <a-button
              v-access:code="'tenant:status'"
              :danger="detail.status === 1"
              size="small"
              @click="handleToggleStatus"
            >
              {{ detail.status === 1 ? "停用" : "启用" }}
            </a-button>
          </div>
        </div>

        <!-- 基本信息卡片 -->
        <a-row :gutter="16" class="mb-4">
          <a-col :span="6">
            <a-card size="small">
              <div class="text-xs text-gray-400">套餐 / 模式</div>
              <div class="mt-1 font-medium">{{ detail.packageName }}</div>
              <a-tag :color="detail.schemaMode === 'shared' ? 'blue' : 'orange'" class="mt-1">
                {{ detail.schemaMode === "shared" ? "共享" : "独立" }}
              </a-tag>
            </a-card>
          </a-col>
          <a-col :span="6">
            <a-card size="small">
              <div class="text-xs text-gray-400">到期时间</div>
              <div class="mt-1 font-medium">{{ detail.expireAt }}</div>
              <div class="mt-1 text-xs">
                <span v-if="remainingDays < 0" class="text-red-500">
                  已过期 {{ Math.abs(remainingDays) }} 天
                </span>
                <span v-else-if="remainingDays <= 7" class="text-orange-500">
                  剩余 {{ remainingDays }} 天
                </span>
                <span v-else class="text-green-600">剩余 {{ remainingDays }} 天</span>
              </div>
            </a-card>
          </a-col>
          <a-col :span="6">
            <a-card size="small">
              <div class="text-xs text-gray-400">联系人</div>
              <div class="mt-1 font-medium">{{ detail.contactName }}</div>
              <div class="mt-1 text-xs text-gray-500">{{ detail.contactPhone || "\u2014" }}</div>
            </a-card>
          </a-col>
          <a-col :span="6">
            <a-card size="small">
              <div class="text-xs text-gray-400">域名</div>
              <div class="mt-1 font-medium">{{ detail.domain || "\u2014" }}</div>
              <div class="mt-1 text-xs text-gray-500">{{ detail.createdAt }}</div>
            </a-card>
          </a-col>
        </a-row>

        <!-- 配额进度 -->
        <a-row v-if="detail.quotas?.length" :gutter="16" class="mb-4">
          <a-col v-for="quota in detail.quotas" :key="quota.key" :span="8">
            <a-card size="small">
              <div class="flex items-center justify-between">
                <div class="text-xs text-gray-400">{{ quotaLabelMap[quota.key] || quota.key }}</div>
                <a-tag v-if="quota.warnLevel" color="orange">达到 {{ quota.warnLevel }}%</a-tag>
              </div>
              <div class="mt-2">
                <template v-if="getQuotaLimit(quota) === 0">
                  <div class="text-lg font-medium">{{ quota.currentUsage }} / 不限</div>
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

        <!-- 底部两栏 -->
        <a-row :gutter="16">
          <a-col :span="12">
            <a-card size="small" title="主题配置">
              <div class="flex items-center gap-3">
                <span class="text-xs text-gray-400">主题色：</span>
                <div
                  :style="{
                    backgroundColor: detail.theme?.primaryColor || '#1677ff',
                    borderRadius: '4px',
                    height: '20px',
                    width: '20px',
                  }"
                ></div>
                <span class="font-mono text-xs">{{ detail.theme?.primaryColor || "#1677ff" }}</span>
              </div>
              <div class="mt-2 flex items-center gap-3">
                <span class="text-xs text-gray-400">暗色模式：</span>
                <span class="text-xs">{{ darkModeLabel }}</span>
              </div>
              <div v-if="detail.logo" class="mt-2 flex items-center gap-3">
                <span class="text-xs text-gray-400">Logo：</span>
                <span class="break-all text-xs">{{ detail.logo }}</span>
              </div>
            </a-card>
          </a-col>
          <a-col :span="12">
            <a-card size="small" title="最近操作">
              <a-empty description="暂无操作记录" />
            </a-card>
          </a-col>
        </a-row>
      </template>
    </a-spin>
  </a-modal>
</template>
