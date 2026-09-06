<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message } from 'ant-design-vue';

import { getTenantPackageListApi, type TenantPackageApi } from '#/api/tenant/package';
import {
  getTenantListApi,
  getTenantRenewRecordsApi,
  renewTenantApi,
  setTenantStatusApi,
  type TenantApi,
} from '#/api/tenant/tenant';
import BusinessDataView from '#/components/business-data-view.vue';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';

import TenantDetail from '../detail/index.vue';
import TenantEdit from './edit.vue';

defineOptions({ name: 'TenantManagement' });

const loading = ref(false);
const dataSource = ref<TenantApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<TenantApi.Item | undefined>();
const detailOpen = ref(false);
const detailTenantId = ref<string>();
const renewOpen = ref(false);
const renewRecord = ref<TenantApi.Item>();
const renewRecords = ref<TenantApi.RenewRecord[]>([]);
const renewForm = reactive({
  months: 12,
  remark: '',
});
const packageOptions = ref<TenantPackageApi.Item[]>([]);
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  contactName: '',
  id: '',
  name: '',
  packageId: undefined as string | undefined,
  schemaMode: undefined as string | undefined,
  status: undefined as number | undefined,
});

const statusMap = computed<Record<number, { color: string; text: string }>>(() => ({
  1: { color: 'green', text: $t('tenant.common.enabled') },
  2: { color: 'red', text: $t('tenant.common.disabled') },
  3: { color: 'orange', text: $t('tenant.status.expired') },
  4: { color: 'gold', text: $t('tenant.status.grace') },
}));

const columns = computed(() => [
  { dataIndex: 'name', title: $t('tenant.list.name'), width: 240 },
  { dataIndex: 'packageName', title: $t('tenant.common.package'), width: 120 },
  { dataIndex: 'contactName', title: $t('tenant.list.contactName'), width: 150 },
  { dataIndex: 'schemaMode', title: $t('tenant.schema.label'), width: 110 },
  { dataIndex: 'expireAt', title: $t('tenant.list.expireAt'), width: 160 },
  { dataIndex: 'status', title: $t('tenant.common.status'), width: 100 },
  { dataIndex: 'sort', title: $t('tenant.common.sort'), width: 80 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('tenant.common.actions'), width: 230 },
]);

const renewColumns = computed(() => [
  { dataIndex: 'months', title: $t('tenant.common.month'), width: 80 },
  { dataIndex: 'oldExpireAt', title: $t('tenant.list.oldExpireAt'), width: 180 },
  { dataIndex: 'newExpireAt', title: $t('tenant.list.newExpireAt'), width: 180 },
  { dataIndex: 'createdAt', title: $t('tenant.common.time'), width: 180 },
]);

/** Calculate remaining days. */
function getRemainingDays(expireAt: string): number {
  return Math.ceil((new Date(expireAt).getTime() - Date.now()) / 86_400_000);
}

/** Get the expiration date color. */
function getExpireColor(expireAt: string): string {
  const days = getRemainingDays(expireAt);
  if (days < 0) return 'red';
  if (days <= 7) return 'orange';
  return '';
}

/** Copy a tenant ID. */
async function handleCopyId(id: string) {
  try {
    await navigator.clipboard.writeText(id);
    message.success($t('tenant.list.copiedTenantId'));
  } catch {
    message.error($t('tenant.list.copyFailed'));
  }
}

async function loadPackageOptions() {
  try {
    const data = await getTenantPackageListApi({ page: 1, pageSize: 1000 });
    packageOptions.value = data.items;
  } catch {
    // Keep the page usable when package options fail to load.
  }
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getTenantListApi({
      contactName: searchForm.contactName || undefined,
      id: searchForm.id || undefined,
      name: searchForm.name || undefined,
      packageId: searchForm.packageId,
      page: pagination.current,
      pageSize: pagination.pageSize,
      schemaMode: searchForm.schemaMode,
      status: searchForm.status,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function handleReset() {
  searchForm.name = '';
  searchForm.id = '';
  searchForm.packageId = undefined;
  searchForm.status = undefined;
  searchForm.schemaMode = undefined;
  searchForm.contactName = '';
  pagination.current = 1;
  loadData();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: TenantApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDetail(record: TenantApi.Item) {
  detailTenantId.value = record.id;
  detailOpen.value = true;
}

async function handleRenew(record: TenantApi.Item) {
  renewRecord.value = record;
  renewForm.months = 12;
  renewForm.remark = '';
  renewOpen.value = true;
  const res = await getTenantRenewRecordsApi(record.id, 1, 5);
  renewRecords.value = res.items;
}

async function handleRenewSubmit() {
  if (!renewRecord.value) return;
  await renewTenantApi(renewRecord.value.id, renewForm.months, renewForm.remark);
  message.success($t('tenant.list.renewSuccess'));
  renewOpen.value = false;
  await loadData();
}

function handleDetailEdit(detail: any) {
  // Open the edit modal from the details modal.
  editRecord.value = detail;
  editOpen.value = true;
}

async function handleToggleStatus(record: TenantApi.Item) {
  const newStatus = record.status === 1 ? 2 : 1;
  const label = newStatus === 1 ? $t('tenant.common.enabled') : $t('tenant.common.disabled');
  try {
    await setTenantStatusApi(record.id, newStatus);
    record.status = newStatus;
    message.success($t('tenant.common.statusChangeSuccess', { status: label }));
  } catch {
    // Keep the original status when the request fails.
  }
}

function handleSuccess() {
  loadData();
}

onMounted(() => {
  loadPackageOptions();
  loadData();
});

function handleDataViewChange() {
  pagination.current = 1;
  void loadData();
}
</script>

<template>
  <BusinessDataView
    resource="tenant"
    :resources="['tenant', 'tenant:quota']"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <div class="p-4">
      <a-card class="mb-4">
        <a-form layout="inline">
          <a-form-item :label="$t('tenant.list.name')">
            <a-input
              v-model:value="searchForm.name"
              allow-clear
              :placeholder="$t('tenant.list.validateName')"
            />
          </a-form-item>
          <a-form-item :label="$t('tenant.common.tenantId')">
            <a-input
              v-model:value="searchForm.id"
              allow-clear
              :placeholder="$t('tenant.list.validateTenantId')"
            />
          </a-form-item>
          <a-form-item :label="$t('tenant.common.package')">
            <a-select
              v-model:value="searchForm.packageId"
              :style="{ width: '160px' }"
              allow-clear
              :placeholder="$t('tenant.list.validatePackage')"
            >
              <a-select-option v-for="pkg in packageOptions" :key="pkg.id" :value="pkg.id">
                {{ pkg.name }}
              </a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item :label="$t('tenant.common.status')">
            <a-select
              v-model:value="searchForm.status"
              :style="{ width: '120px' }"
              allow-clear
              :placeholder="$t('tenant.common.select')"
            >
              <a-select-option :value="1">{{ $t('tenant.common.enabled') }}</a-select-option>
              <a-select-option :value="2">{{ $t('tenant.common.disabled') }}</a-select-option>
              <a-select-option :value="3">{{ $t('tenant.status.expired') }}</a-select-option>
              <a-select-option :value="4">{{ $t('tenant.status.grace') }}</a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item :label="$t('tenant.schema.label')">
            <a-select
              v-model:value="searchForm.schemaMode"
              :style="{ width: '120px' }"
              allow-clear
              :placeholder="$t('tenant.common.select')"
            >
              <a-select-option value="shared">{{ $t('tenant.schema.shared') }}</a-select-option>
              <a-select-option value="isolated">{{ $t('tenant.schema.isolated') }}</a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item :label="$t('tenant.list.contactName')">
            <a-input
              v-model:value="searchForm.contactName"
              allow-clear
              :placeholder="$t('tenant.list.validateContact')"
            />
          </a-form-item>
          <a-form-item>
            <a-button type="primary" @click="handleSearch">
{{
              $t('tenant.common.search')
            }}
</a-button>
            <a-button class="ml-2" @click="handleReset">{{ $t('tenant.common.reset') }}</a-button>
          </a-form-item>
        </a-form>
      </a-card>

      <a-card>
        <div class="mb-4 flex items-center justify-between">
          <span class="text-lg font-medium">{{ $t('tenant.list.title') }}</span>
          <a-button v-access:code="'tenant:edit'" type="primary" @click="handleAdd">
            {{ $t('tenant.list.create') }}
          </a-button>
        </div>
        <a-table
          :columns="columns"
          :data-source="dataSource"
          :loading="loading"
          :pagination="{
            current: pagination.current,
            pageSize: pagination.pageSize,
            total: pagination.total,
            showSizeChanger: true,
            showTotal: (total: number) => $t('tenant.list.total', { total }),
          }"
          :scroll="{ x: 'max-content' }"
          row-key="id"
          size="middle"
          @change="handleTableChange"
        >
          <template #bodyCell="{ column, record }">
            <!-- Tenant name with secondary ID -->
            <template v-if="column.dataIndex === 'name'">
              <div>
                <div class="font-medium">{{ record.name }}</div>
                <div class="text-xs text-gray-400">
                  {{ record.domain || '\u2014' }}
                </div>
                <div class="flex items-center gap-1 text-xs text-gray-400">
                  <span class="font-mono">{{ record.id }}</span>
                  <a-button size="small" type="link" @click.stop="handleCopyId(record.id)">
                    {{ $t('tenant.list.copy') }}
                  </a-button>
                </div>
              </div>
            </template>

            <!-- Package -->
            <template v-if="column.dataIndex === 'packageName'">
              <a-tag color="blue">{{ record.packageName }}</a-tag>
            </template>

            <!-- Contact -->
            <template v-if="column.dataIndex === 'contactName'">
              <div>{{ record.contactName }}</div>
              <div v-if="record.contactPhone" class="text-xs text-gray-400">
                {{ record.contactPhone }}
              </div>
            </template>

            <!-- Schema mode -->
            <template v-if="column.dataIndex === 'schemaMode'">
              <a-tag :color="record.schemaMode === 'shared' ? 'blue' : 'orange'">
                {{
                  record.schemaMode === 'shared'
                    ? $t('tenant.schema.shared')
                    : $t('tenant.schema.isolated')
                }}
              </a-tag>
            </template>

            <!-- Expiration -->
            <template v-if="column.dataIndex === 'expireAt'">
              <span :style="{ color: getExpireColor(record.expireAt) }">
                {{ record.expireAt }}
              </span>
              <div v-if="getRemainingDays(record.expireAt) <= 7" class="text-xs">
                <span v-if="getRemainingDays(record.expireAt) < 0" class="text-red-500">
                  {{
                    $t('tenant.list.daysExpired', {
                      days: Math.abs(getRemainingDays(record.expireAt)),
                    })
                  }}
                </span>
                <span v-else class="text-orange-500">
                  {{ $t('tenant.list.daysRemaining', { days: getRemainingDays(record.expireAt) }) }}
                </span>
              </div>
            </template>

            <!-- Status -->
            <template v-if="column.dataIndex === 'status'">
              <a-tag :color="statusMap[record.status as number]?.color">
                {{ statusMap[record.status as number]?.text }}
              </a-tag>
            </template>

            <!-- Actions -->
            <template v-if="column.key === 'action'">
              <a-button size="small" type="link" @click="handleDetail(record)">
                {{ $t('tenant.list.detail') }}
              </a-button>
              <a-button
                v-access:code="'tenant:edit'"
                size="small"
                type="link"
                @click="handleEdit(record)"
              >
                {{ $t('tenant.common.edit') }}
              </a-button>
              <a-button
                v-access:code="'tenant:renew'"
                size="small"
                type="link"
                @click="handleRenew(record)"
              >
                {{ $t('tenant.list.renew') }}
              </a-button>
              <a-button
                v-access:code="'tenant:status'"
                :danger="record.status === 1"
                size="small"
                type="link"
                @click="handleToggleStatus(record)"
              >
                {{
                  record.status === 1 ? $t('tenant.common.disabled') : $t('tenant.common.enabled')
                }}
              </a-button>
            </template>
          </template>
        </a-table>
      </a-card>

      <TenantEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
      <TenantDetail
        v-model:open="detailOpen"
        :tenant-id="detailTenantId"
        @edit="handleDetailEdit"
        @status-change="loadData"
      />
      <a-modal
        v-model:open="renewOpen"
        :title="$t('tenant.list.renewTitle')"
        @ok="handleRenewSubmit"
      >
        <a-form :label-col="{ span: 5 }">
          <a-form-item :label="$t('tenant.common.tenant')">
            <a-input :value="renewRecord?.name" disabled />
          </a-form-item>
          <a-form-item :label="$t('tenant.list.renewMonths')" required>
            <a-input-number v-model:value="renewForm.months" :min="1" style="width: 100%" />
          </a-form-item>
          <a-form-item :label="$t('tenant.common.remark')">
            <a-textarea v-model:value="renewForm.remark" :rows="3" />
          </a-form-item>
        </a-form>
        <a-divider>{{ $t('tenant.list.renewRecords') }}</a-divider>
        <a-table
          :scroll="{ x: 'max-content' }"
          :columns="renewColumns"
          :data-source="renewRecords"
          :pagination="false"
          row-key="id"
          size="small"
        />
      </a-modal>
    </div>
  </BusinessDataView>
</template>
