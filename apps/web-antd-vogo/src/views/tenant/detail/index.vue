<script lang="ts" setup>
import { computed, onMounted, ref } from "vue";

import { useRoute, useRouter } from "vue-router";

import { message } from "ant-design-vue";

import { getTenantDetailApi, setTenantStatusApi, type TenantApi } from "#/api/tenant/tenant";

defineOptions({ name: "TenantDetail" });

const route = useRoute();
const router = useRouter();
const loading = ref(false);
const detail = ref<TenantApi.Detail>();

const tenantId = computed(() => route.params.id as string);

const statusMap: Record<number, { color: string; text: string }> = {
  1: { color: "green", text: "启用" },
  2: { color: "red", text: "停用" },
  3: { color: "orange", text: "已过期" },
  4: { color: "gold", text: "宽限期" },
};

/** 计算剩余天数 */
const remainingDays = computed(() => {
  if (!detail.value?.expireAt) return 0;
  return Math.ceil(
    (new Date(detail.value.expireAt).getTime() - Date.now()) / 86_400_000,
  );
});

/** 配额名称映射 */
const quotaLabelMap: Record<string, string> = {
  max_apps: "应用数",
  max_storage: "存储(MB)",
  max_users: "用户数",
};

/** 获取配额生效值 */
function getQuotaLimit(q: TenantApi.QuotaInfo): number {
  return q.overrideValue ?? q.packageValue;
}

/** 计算配额百分比 */
function getQuotaPercent(q: TenantApi.QuotaInfo): number {
  const limit = getQuotaLimit(q);
  if (limit === 0) return 0; // 不限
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
  loading.value = true;
  try {
    detail.value = await getTenantDetailApi(tenantId.value);
  } finally {
    loading.value = false;
  }
}

function handleBack() {
  router.push("/tenant/list");
}

function handleEdit() {
  // 返回列表页并触发编辑（简化处理：跳转到列表页）
  router.push("/tenant/list");
}

async function handleToggleStatus() {
  if (!detail.value) return;
  const newStatus = detail.value.status === 1 ? 2 : 1;
  const label = newStatus === 1 ? "启用" : "停用";
  try {
    await setTenantStatusApi(detail.value.id, newStatus);
    detail.value.status = newStatus;
    message.success(`${label}成功`);
  } catch {
    // 忽略
  }
}

onMounted(() => {
  loadDetail();
});
</script>

<template>
  <div class="p-4">
    <a-spin :spinning="loading">
      <!-- 顶部操作栏 -->
      <a-card class="mb-4">
        <div class="flex items-center justify-between">
          <div class="flex items-center gap-3">
            <a-button @click="handleBack">返回</a-button>
            <template v-if="detail">
              <span class="text-xl font-medium">{{ detail.name }}</span>
              <span class="font-mono text-sm text-gray-400">{{ detail.id }}</span>
              <a-tag :color="statusMap[detail.status]?.color">
                {{ statusMap[detail.status]?.text }}
              </a-tag>
            </template>
          </div>
          <div v-if="detail" class="flex gap-2">
            <a-button type="primary" @click="handleEdit">编辑</a-button>
            <a-button
              :danger="detail.status === 1"
              @click="handleToggleStatus"
            >
              {{ detail.status === 1 ? "停用" : "启用" }}
            </a-button>
          </div>
        </div>
      </a-card>

      <template v-if="detail">
        <!-- 基本信息卡片 -->
        <a-row :gutter="16" class="mb-4">
          <a-col :span="6">
            <a-card size="small">
              <div class="text-sm text-gray-400">套餐 / 模式</div>
              <div class="mt-1 text-base font-medium">
                {{ detail.packageName }}
              </div>
              <a-tag
                :color="detail.schemaMode === 'shared' ? 'blue' : 'orange'"
                class="mt-1"
              >
                {{ detail.schemaMode === "shared" ? "共享" : "独立" }}
              </a-tag>
            </a-card>
          </a-col>
          <a-col :span="6">
            <a-card size="small">
              <div class="text-sm text-gray-400">到期时间 / 剩余天数</div>
              <div class="mt-1 text-base font-medium">{{ detail.expireAt }}</div>
              <div class="mt-1 text-sm">
                <span v-if="remainingDays < 0" class="text-red-500">
                  已过期 {{ Math.abs(remainingDays) }} 天
                </span>
                <span
                  v-else-if="remainingDays <= 7"
                  class="text-orange-500"
                >
                  剩余 {{ remainingDays }} 天
                </span>
                <span v-else class="text-green-600">
                  剩余 {{ remainingDays }} 天
                </span>
              </div>
            </a-card>
          </a-col>
          <a-col :span="6">
            <a-card size="small">
              <div class="text-sm text-gray-400">联系人 / 电话</div>
              <div class="mt-1 text-base font-medium">{{ detail.contactName }}</div>
              <div class="mt-1 text-sm text-gray-500">
                {{ detail.contactPhone || "\u2014" }}
              </div>
            </a-card>
          </a-col>
          <a-col :span="6">
            <a-card size="small">
              <div class="text-sm text-gray-400">域名 / 创建时间</div>
              <div class="mt-1 text-base font-medium">
                {{ detail.domain || "\u2014" }}
              </div>
              <div class="mt-1 text-sm text-gray-500">{{ detail.createdAt }}</div>
            </a-card>
          </a-col>
        </a-row>

        <!-- 配额进度 -->
        <a-row v-if="detail.quotas?.length" :gutter="16" class="mb-4">
          <a-col v-for="quota in detail.quotas" :key="quota.key" :span="8">
            <a-card size="small">
              <div class="text-sm text-gray-400">
                {{ quotaLabelMap[quota.key] || quota.key }}
              </div>
              <div class="mt-2">
                <template v-if="getQuotaLimit(quota) === 0">
                  <!-- 不限 -->
                  <div class="text-lg font-medium">{{ quota.currentUsage }} / 不限</div>
                </template>
                <template v-else>
                  <a-progress
                    :percent="getQuotaPercent(quota)"
                    :stroke-color="getQuotaColor(quota)"
                    size="small"
                  />
                  <div class="mt-1 text-sm text-gray-500">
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
                <div class="text-sm text-gray-400">主题色：</div>
                <div
                  :style="{
                    backgroundColor: detail.theme?.primaryColor || '#1677ff',
                    borderRadius: '4px',
                    height: '24px',
                    width: '24px',
                  }"
                />
                <span class="font-mono text-sm">
                  {{ detail.theme?.primaryColor || "#1677ff" }}
                </span>
              </div>
              <div class="mt-3 flex items-center gap-3">
                <div class="text-sm text-gray-400">暗色模式：</div>
                <span class="text-sm">{{ darkModeLabel }}</span>
              </div>
              <div v-if="detail.logo" class="mt-3 flex items-center gap-3">
                <div class="text-sm text-gray-400">Logo：</div>
                <span class="break-all text-sm">{{ detail.logo }}</span>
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
  </div>
</template>
