<script lang="ts" setup>
import type { StorageConfigApi } from '#/api/system/storage-config';

import { computed, onMounted, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  createStorageConfigApi,
  deleteStorageConfigApi,
  getStorageConfigListApi,
  getStorageConfigUsageApi,
  migrateStorageConfigApi,
  setDefaultStorageConfigApi,
  testStorageConfigApi,
  updateStorageConfigApi,
} from '#/api/system/storage-config';
import BusinessDataView from '#/components/business-data-view.vue';
import DictTag from '#/components/dict-tag.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useDictOptions } from '#/composables/use-dict-options';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { storageDriverLabel } from '#/utils/code-labels';
import { formatFileSize } from '#/utils/format-file-size';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { validateEditorForm } from '#/utils/validate-editor-form';

import StorageMigrations from './migrations.vue';
import { STORAGE_DRIVERS, storageDriverGuide } from './storage-drivers';
import { canMigrateFrom, migrationTargets } from './storage-migration';

defineOptions({ name: 'StorageConfigManagement' });

const statusOptions = useDictOptions(() => 'sys_common_status');
const loading = ref(false);
const items = ref<StorageConfigApi.Item[]>([]);
const editOpen = ref(false);
const saving = ref(false);
const editing = ref<StorageConfigApi.Item | undefined>();
const testingId = ref('');
const form = ref<StorageConfigApi.EditParams>(emptyForm());
const formRef = ref();

const columns = computed(() => [
  {
    dataIndex: 'name',
    ellipsis: true,
    title: $t('system.texts.storageConfigName'),
    width: LIST_WIDTH.nameWithBadges,
  },
  { dataIndex: 'driver', title: $t('system.texts.storageDriver'), width: 100 },
  { dataIndex: 'localPath', title: $t('system.texts.localPath'), width: 260 },
  { dataIndex: 'endpoint', title: $t('listColumns.endpoint'), width: 260 },
  { dataIndex: 'bucket', title: $t('listColumns.bucket'), width: 200 },
  { align: 'right' as const, key: 'fileCount', title: $t('system.texts.fileCount'), width: 130 },
  { align: 'right' as const, key: 'totalSize', title: $t('listColumns.totalSize'), width: 140 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: LIST_WIDTH.status },
  createActionColumn('more', 220),
]);

const isLocal = computed(() => form.value.driver === 'local');
const driverGuide = computed(() => storageDriverGuide(form.value.driver));
// 已有附件或租户备份使用的配置不能修改存储位置，只能改名称、状态、凭据和公开域名。
const locationLocked = computed(() => Boolean(editing.value?.inUse));

const rules = computed(() => ({
  bucket: [{ message: $t('system.texts.enterABucket'), required: !isLocal.value }],
  endpoint: [{ message: $t('system.texts.enterAnEndpoint'), required: !isLocal.value }],
  localPath: [{ message: $t('system.texts.enterALocalPath'), required: isLocal.value }],
  region: [
    { message: $t('system.texts.enterARegion'), required: driverGuide.value.regionRequired },
  ],
  name: [{ message: $t('system.texts.enterAStorageConfigName'), required: true }],
}));

function emptyForm(): StorageConfigApi.EditParams {
  return {
    accessKey: '',
    bucket: '',
    driver: 'local',
    endpoint: '',
    localPath: '',
    name: '',
    publicBaseUrl: '',
    region: '',
    remark: '',
    secretKey: '',
    status: 1,
  };
}

const usage = ref<Record<string, StorageConfigApi.Usage>>({});
async function loadData() {
  loading.value = true;
  try {
    const [list, stats] = await Promise.all([
      getStorageConfigListApi(),
      getStorageConfigUsageApi(),
    ]);
    items.value = list.items;
    usage.value = Object.fromEntries(stats.items.map((item) => [item.configId, item]));
  } finally {
    loading.value = false;
  }
}

function fileCount(item: StorageConfigApi.Item) {
  return usage.value[item.id]?.fileCount ?? 0;
}

const migrationsRef = ref<InstanceType<typeof StorageMigrations>>();
const migrateOpen = ref(false);
const migrating = ref(false);
const migrateSource = ref<StorageConfigApi.Item>();
const migrateTarget = ref<string>();
const targetOptions = computed(() =>
  migrateSource.value
    ? migrationTargets(items.value, migrateSource.value.id).map((item) => ({
        label: item.name,
        value: item.id,
      }))
    : [],
);
function openMigrate(item: StorageConfigApi.Item) {
  migrateSource.value = item;
  migrateTarget.value = undefined;
  migrateOpen.value = true;
}
async function handleMigrate() {
  if (!migrateSource.value || !migrateTarget.value) {
    message.warning($t('system.texts.selectMigrationTarget'));
    return;
  }
  migrating.value = true;
  try {
    await migrateStorageConfigApi(migrateSource.value.id, migrateTarget.value);
    message.success($t('system.texts.storageMigrationStarted'));
    migrateOpen.value = false;
    await migrationsRef.value?.reload();
  } finally {
    migrating.value = false;
  }
}

function openEdit(item?: StorageConfigApi.Item) {
  editing.value = item;
  form.value = item
    ? {
        accessKey: item.accessKey,
        bucket: item.bucket,
        driver: item.driver,
        endpoint: item.endpoint,
        id: item.id,
        localPath: item.localPath,
        name: item.name,
        publicBaseUrl: item.publicBaseUrl,
        region: item.region,
        remark: item.remark,
        secretKey: '',
        status: item.status,
      }
    : emptyForm();
  editOpen.value = true;
}

async function handleSave() {
  // 校验未通过时表单已在对应字段下显示原因，不再保存。
  if (!(await validateEditorForm(formRef.value))) return;
  saving.value = true;
  try {
    const { id: recordId, ...writeFields } = form.value;
    await (recordId
      ? updateStorageConfigApi({ ...writeFields, id: recordId })
      : createStorageConfigApi(writeFields));
    message.success($t('system.texts.operationSuccessful'));
    editOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

async function handleTest(item: StorageConfigApi.Item) {
  testingId.value = item.id;
  try {
    await testStorageConfigApi(item.id);
    message.success($t('system.texts.storageConnectivityOk'));
  } finally {
    testingId.value = '';
  }
}

function handleSetDefault(item: StorageConfigApi.Item) {
  Modal.confirm({
    content: $t('system.texts.setDefaultStorageConfirm'),
    title: item.name,
    async onOk() {
      await setDefaultStorageConfigApi(item.id);
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

function handleDelete(item: StorageConfigApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteStorageConfigConfirm'),
    okButtonProps: { danger: true },
    title: item.name,
    async onOk() {
      await deleteStorageConfigApi(item.id);
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

onMounted(loadData);
</script>

<template>
  <BusinessDataView
    fill
    v-access:code="'system:storage-config:list'"
    :description="$t('system.texts.storageConfigHint')"
    :title="$t('navigation.StorageConfigManagement')"
  >
    <template #extra>
      <a-button v-access:code="'system:storage-config:edit'" type="primary" @click="openEdit()">
        {{ $t('system.texts.addStorageConfig') }}
      </a-button>
    </template>
    <a-table
      main-table
      :columns="columns"
      :data-source="items"
      :loading="loading"
      :pagination="false"
      :scroll="{ x: 'max-content' }"
      row-key="id"
      size="middle"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'name'">
          <div class="flex min-w-0 items-center gap-2">
            <span class="min-w-0 truncate" :title="record.name">{{ record.name }}</span>
            <a-tag
              v-if="record.isDefault"
              class="!me-0 max-w-[32%] shrink-0 truncate"
              :title="$t('system.texts.defaultStorage')"
              color="blue"
            >
              {{ $t('system.texts.defaultStorage') }}
            </a-tag>
            <a-tag
              v-if="record.inUse"
              class="!me-0 max-w-[32%] shrink-0 truncate"
              :title="$t('system.texts.storageInUse')"
              >{{ $t('system.texts.storageInUse') }}</a-tag
            >
          </div>
        </template>
        <template v-if="column.dataIndex === 'driver'">
          {{ storageDriverLabel(record.driver) }}
        </template>
        <template v-if="column.dataIndex === 'localPath'">
          {{ record.driver === 'local' ? record.localPath : '—' }}
        </template>
        <template v-if="column.dataIndex === 'endpoint' || column.dataIndex === 'bucket'">
          {{ record.driver === 'local' ? '—' : record[column.dataIndex] || '—' }}
        </template>
        <template v-if="column.key === 'fileCount'">{{
          fileCount(record as StorageConfigApi.Item)
        }}</template>
        <template v-if="column.key === 'totalSize'">
          {{ formatFileSize(usage[record.id]?.totalSize ?? 0) }}
        </template>
        <template v-if="column.dataIndex === 'status'">
          <DictTag type="sys_common_status" :value="record.status" />
        </template>
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            {
              key: 'openEdit',
              label: $t('system.texts.edit'),
              access: 'system:storage-config:edit',
              run: () => openEdit(record as StorageConfigApi.Item),
            },
            {
              key: 'handleTest',
              label: $t('system.texts.testConnectivity'),
              access: 'system:storage-config:test',
              loading: testingId === record.id,
              run: () => handleTest(record as StorageConfigApi.Item),
            },
            {
              key: 'handleSetDefault',
              label: $t('system.texts.setAsDefault'),
              access: 'system:storage-config:edit',
              visible: Boolean(!record.isDefault && record.status === 1),
              run: () => handleSetDefault(record as StorageConfigApi.Item),
            },
            {
              key: 'openMigrate',
              label: $t('system.texts.migrateFiles'),
              access: 'system:storage-config:migrate',
              visible: Boolean(
                canMigrateFrom(
                  record as StorageConfigApi.Item,
                  fileCount(record as StorageConfigApi.Item),
                ),
              ),
              run: () => openMigrate(record as StorageConfigApi.Item),
            },
            {
              key: 'handleDelete',
              label: $t('system.texts.delete'),
              access: 'system:storage-config:delete',
              visible: Boolean(!record.isDefault && !record.inUse),
              danger: true,
              run: () => handleDelete(record as StorageConfigApi.Item),
            },
          ]"
        />
      </template>
    </a-table>
    <StorageMigrations ref="migrationsRef" :configs="items" @finished="loadData" />

    <a-modal
      centered
      v-model:open="migrateOpen"
      :confirm-loading="migrating"
      :title="$t('system.texts.migrateFilesOfArg0', { arg0: migrateSource?.name ?? '' })"
      @ok="handleMigrate"
    >
      <a-alert
        class="mb-4"
        :message="$t('system.texts.storageMigrationHint')"
        show-icon
        type="info"
      />
      <a-form layout="vertical">
        <a-form-item :label="$t('system.texts.migrationTarget')" required>
          <a-select
            v-model:value="migrateTarget"
            :options="targetOptions"
            :placeholder="$t('system.texts.selectMigrationTarget')"
          />
        </a-form-item>
      </a-form>
    </a-modal>

    <FormDrawer
      v-model:open="editOpen"
      :confirm-loading="saving"
      :title="editing ? $t('system.texts.editStorageConfig') : $t('system.texts.addStorageConfig')"
      @ok="handleSave"
      icon="lucide:database"
    >
      <a-alert
        v-if="locationLocked"
        class="mb-4"
        :message="$t('system.texts.storageLocationLocked')"
        show-icon
        type="info"
      />
      <a-form layout="vertical" ref="formRef" scroll-to-first-error :model="form" :rules="rules">
        <FormSection :title="$t('formLayout.basic')" icon="lucide:database">
          <a-form-item :label="$t('system.texts.storageConfigName')" name="name">
            <a-input v-model:value="form.name" />
          </a-form-item>
          <a-form-item :label="$t('system.texts.storageDriver')" name="driver">
            <a-select
              v-model:value="form.driver"
              :disabled="locationLocked"
              :options="
                STORAGE_DRIVERS.map((value) => ({ label: storageDriverLabel(value), value }))
              "
            />
          </a-form-item>
        </FormSection>
        <FormSection :title="$t('formLayout.connection')" icon="lucide:cable">
          <a-form-item
            class="field-wide"
            v-if="isLocal"
            :extra="$t('system.texts.localPathHint')"
            :label="$t('system.texts.localPath')"
            name="localPath"
          >
            <a-input
              v-model:value="form.localPath"
              :disabled="locationLocked"
              placeholder="default"
            />
          </a-form-item>
          <template v-else>
            <a-form-item :extra="driverGuide.endpointHint" label="Endpoint" name="endpoint">
              <a-input
                v-model:value="form.endpoint"
                :disabled="locationLocked"
                :placeholder="driverGuide.endpointPlaceholder"
              />
            </a-form-item>
            <a-form-item :extra="driverGuide.bucketHint" label="Bucket" name="bucket">
              <a-input v-model:value="form.bucket" :disabled="locationLocked" />
            </a-form-item>
            <a-form-item :extra="driverGuide.regionHint" label="Region" name="region">
              <a-input
                v-model:value="form.region"
                :disabled="locationLocked"
                :placeholder="driverGuide.regionPlaceholder"
              />
            </a-form-item>
            <a-form-item
              class="field-wide"
              :label="$t('system.texts.publicAccessDomain')"
              name="publicBaseUrl"
            >
              <a-input v-model:value="form.publicBaseUrl" placeholder="https://" />
            </a-form-item>
            <a-form-item label="AccessKey" name="accessKey">
              <a-input v-model:value="form.accessKey" autocomplete="off" />
            </a-form-item>
            <a-form-item class="field-wide" label="SecretKey" name="secretKey">
              <a-input-password
                v-model:value="form.secretKey"
                autocomplete="new-password"
                :placeholder="editing?.hasSecret ? $t('system.texts.secretKeptWhenEmpty') : ''"
              />
            </a-form-item>
          </template>
        </FormSection>
        <FormSection :title="$t('formLayout.settings')" icon="lucide:settings">
          <a-form-item :label="$t('system.texts.status')" name="status">
            <a-radio-group v-model:value="form.status">
              <a-radio v-for="item in statusOptions" :key="item.value" :value="Number(item.value)">
                {{ item.label }}
              </a-radio>
            </a-radio-group>
          </a-form-item>
          <a-form-item class="field-wide" :label="$t('system.texts.remarks')" name="remark">
            <a-textarea v-model:value="form.remark" :rows="2" />
          </a-form-item>
        </FormSection>
      </a-form>
    </FormDrawer>
  </BusinessDataView>
</template>
