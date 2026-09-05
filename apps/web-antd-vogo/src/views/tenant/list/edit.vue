<script lang="ts" setup>
import { computed, nextTick, reactive, ref, watch } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  getTenantPackageDetailApi,
  getTenantPackageListApi,
  type TenantPackageApi,
} from '#/api/tenant/package';
import { editTenantApi, type TenantApi } from '#/api/tenant/tenant';
import { $t } from '#/locales';
import { createDatePickerPresets } from '#/utils/date-picker-presets';

defineOptions({ name: 'TenantEdit' });

const props = defineProps<{
  record?: TenantApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>('open', { default: false });

const datePickerPresets = computed(() => createDatePickerPresets());
const confirmLoading = ref(false);
const formRef = ref();
const activeTab = ref('basic');
const packageOptions = ref<TenantPackageApi.Item[]>([]);

/** Tenant edit form state. */
const formState = ref<TenantApi.EditParams>({
  contactEmail: '',
  contactName: '',
  contactPhone: '',
  domain: '',
  expireAt: '',
  graceDays: 7,
  logo: '',
  name: '',
  packageId: '',
  remark: '',
  schemaMode: 'shared',
  sort: 0,
  status: 1,
  systemName: '',
  theme: { darkMode: 'auto', primaryColor: '#1677ff' },
});

/** Quota override row state. */
interface QuotaRow {
  customEnabled: boolean;
  key: string;
  labelKey: string;
  overrideValue: null | number;
  packageDefault: number;
}

const quotaRows = reactive<QuotaRow[]>([
  {
    customEnabled: false,
    key: 'max_users',
    labelKey: 'tenant.list.maxUsers',
    overrideValue: null,
    packageDefault: 0,
  },
  {
    customEnabled: false,
    key: 'max_storage',
    labelKey: 'tenant.list.maxStorage',
    overrideValue: null,
    packageDefault: 0,
  },
]);

const currentPackageName = computed(() => {
  const pkg = packageOptions.value.find((p) => p.id === formState.value.packageId);
  return pkg?.name ?? '';
});

const isEditing = computed(() => !!props.record);

const rules = computed(() => ({
  contactName: [{ message: $t('tenant.list.validateContact'), required: true, trigger: 'blur' }],
  expireAt: [{ message: $t('tenant.list.validateExpireAt'), required: true, trigger: 'change' }],
  name: [{ message: $t('tenant.list.validateName'), required: true, trigger: 'blur' }],
  packageId: [{ message: $t('tenant.list.validatePackage'), required: true, trigger: 'change' }],
}));

const quotaColumns = computed(() => [
  { dataIndex: 'labelKey', title: $t('tenant.list.quotaItem'), width: 140 },
  { dataIndex: 'packageDefault', title: $t('tenant.list.packageDefault'), width: 120 },
  { key: 'custom', title: $t('tenant.list.useCustom'), width: 80 },
  { key: 'override', title: $t('tenant.list.override'), width: 140 },
  { key: 'effective', title: $t('tenant.list.effective'), width: 120 },
]);

/** Load package options. */
async function loadPackageOptions() {
  try {
    const data = await getTenantPackageListApi({ page: 1, pageSize: 1000 });
    packageOptions.value = data.items;
  } catch {
    // Keep the form usable when package options fail to load.
  }
}

/** Load package defaults after the selected package changes. */
async function loadPackageDefaults(packageId: string) {
  if (!packageId) return;
  try {
    const detail = await getTenantPackageDetailApi(packageId);
    const defaultMap: Record<string, number> = {
      max_storage: detail.maxStorage,
      max_users: detail.maxUsers,
    };
    for (const row of quotaRows) {
      row.packageDefault = defaultMap[row.key] ?? 0;
    }
  } catch {
    // Preserve the current quota values when package details fail to load.
  }
}

/** Reset an override after custom quota is disabled. */
function handleCustomToggle(row: QuotaRow) {
  if (!row.customEnabled) {
    row.overrideValue = null;
  }
}

/** Get the effective quota value. */
function getEffectiveValue(row: QuotaRow): number | string {
  if (row.customEnabled && row.overrideValue !== null) {
    return row.overrideValue === 0 ? $t('tenant.common.unlimited') : row.overrideValue;
  }
  return row.packageDefault === 0 ? $t('tenant.common.unlimited') : row.packageDefault;
}

watch(open, async (val) => {
  if (val) {
    activeTab.value = 'basic';
    await loadPackageOptions();
    await nextTick();
    if (props.record) {
      // Populate basic information in edit mode.
      formState.value = {
        contactEmail: '',
        contactName: props.record.contactName,
        contactPhone: props.record.contactPhone,
        domain: props.record.domain,
        expireAt: props.record.expireAt,
        graceDays: 7,
        id: props.record.id,
        logo: '',
        name: props.record.name,
        packageId: props.record.packageId,
        remark: '',
        schemaMode: props.record.schemaMode,
        sort: 0,
        status: props.record.status,
        systemName: props.record.systemName || '',
        theme: { darkMode: 'auto', primaryColor: '#1677ff' },
      };
      // Load package defaults.
      await loadPackageDefaults(props.record.packageId);
    } else {
      formState.value = {
        contactEmail: '',
        contactName: '',
        contactPhone: '',
        domain: '',
        expireAt: '',
        graceDays: 7,
        logo: '',
        name: '',
        packageId: '',
        remark: '',
        schemaMode: 'shared',
        sort: 0,
        status: 1,
        systemName: '',
        theme: { darkMode: 'auto', primaryColor: '#1677ff' },
      };
      // Reset quota overrides.
      for (const row of quotaRows) {
        row.customEnabled = false;
        row.overrideValue = null;
        row.packageDefault = 0;
      }
    }
  }
});

/** Watch package changes while the modal is open. */
watch(
  () => formState.value.packageId,
  (val) => {
    if (val && open.value) {
      loadPackageDefaults(val);
    }
  },
);

async function handleOk() {
  try {
    await formRef.value?.validateFields();
    confirmLoading.value = true;
    const result = await editTenantApi({
      ...formState.value,
    });
    message.success($t('tenant.common.operationSuccess'));
    open.value = false;
    emit('success');

    // Show the initial administrator password after creation.
    if (!props.record && result?.adminPassword) {
      Modal.info({
        content: $t('tenant.list.createdAdminPassword', { password: result.adminPassword }),
        title: $t('tenant.list.createSuccess'),
      });
    }
  } finally {
    confirmLoading.value = false;
  }
}
</script>

<template>
  <a-modal
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :title="isEditing ? $t('tenant.list.edit') : $t('tenant.list.new')"
    :width="720"
    @ok="handleOk"
  >
    <a-tabs v-model:active-key="activeTab">
      <!-- Basic information tab -->
      <a-tab-pane key="basic" :tab="$t('tenant.list.tabBasic')">
        <a-form ref="formRef" :label-col="{ span: 6 }" :model="formState" :rules="rules">
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item :label="$t('tenant.list.name')" name="name">
                <a-input
                  v-model:value="formState.name"
                  :placeholder="$t('tenant.list.validateName')"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item :label="$t('tenant.common.tenantId')" name="id">
                <a-input
                  v-model:value="formState.id"
                  :disabled="isEditing"
                  :placeholder="$t('tenant.list.tenantIdPlaceholder')"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item :label="$t('tenant.common.package')" name="packageId">
                <a-select
                  v-model:value="formState.packageId"
                  :placeholder="$t('tenant.list.validatePackage')"
                >
                  <a-select-option v-for="pkg in packageOptions" :key="pkg.id" :value="pkg.id">
                    {{ pkg.name }}
                  </a-select-option>
                </a-select>
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item :label="$t('tenant.schema.label')" name="schemaMode">
                <a-radio-group v-model:value="formState.schemaMode" :disabled="isEditing">
                  <a-radio value="shared">{{ $t('tenant.schema.shared') }}</a-radio>
                  <a-radio value="isolated">{{ $t('tenant.schema.isolated') }}</a-radio>
                </a-radio-group>
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item :label="$t('tenant.list.contactName')" name="contactName">
                <a-input
                  v-model:value="formState.contactName"
                  :placeholder="$t('tenant.list.validateContact')"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item :label="$t('tenant.list.contactPhone')" name="contactPhone">
                <a-input
                  v-model:value="formState.contactPhone"
                  :placeholder="$t('tenant.list.validateContactPhone')"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item :label="$t('tenant.list.contactEmail')" name="contactEmail">
                <a-input
                  v-model:value="formState.contactEmail"
                  :placeholder="$t('tenant.list.validateContactEmail')"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item :label="$t('tenant.list.expireAt')" name="expireAt">
                <a-date-picker
                  v-model:value="formState.expireAt"
                  :presets="datePickerPresets"
                  :placeholder="$t('tenant.list.validateExpireAt')"
                  style="width: 100%"
                  value-format="YYYY-MM-DD"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item :label="$t('tenant.list.graceDays')" name="graceDays">
                <a-input-number
                  v-model:value="formState.graceDays"
                  :min="0"
                  :placeholder="$t('tenant.list.validateGraceDays')"
                  style="width: 100%"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item :label="$t('tenant.common.status')" name="status">
                <a-select
                  v-model:value="formState.status"
                  :placeholder="$t('tenant.list.validateStatus')"
                >
                  <a-select-option :value="1">{{ $t('tenant.common.enabled') }}</a-select-option>
                  <a-select-option :value="2">{{ $t('tenant.common.disabled') }}</a-select-option>
                </a-select>
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item :label="$t('tenant.common.sort')" name="sort">
                <a-input-number
                  v-model:value="formState.sort"
                  :min="0"
                  :placeholder="$t('tenant.list.sortPlaceholder')"
                  style="width: 100%"
                />
              </a-form-item>
            </a-col>
            <a-col :span="24">
              <a-form-item
                :label-col="{ span: 3 }"
                :label="$t('tenant.common.remark')"
                name="remark"
              >
                <a-textarea
                  v-model:value="formState.remark"
                  :rows="3"
                  :placeholder="$t('tenant.list.remarkPlaceholder')"
                />
              </a-form-item>
            </a-col>
          </a-row>
        </a-form>
      </a-tab-pane>

      <!-- Domain and theme tab -->
      <a-tab-pane key="domain" :tab="$t('tenant.list.tabDomainTheme')">
        <a-form :label-col="{ span: 5 }" :model="formState">
          <a-form-item :label="$t('tenant.list.domain')" name="domain">
            <a-input
              v-model:value="formState.domain"
              :placeholder="$t('tenant.list.domainPlaceholder')"
            />
            <a-alert class="mt-2" :message="$t('tenant.list.domainHint')" show-icon type="info" />
          </a-form-item>
          <a-form-item label="Logo URL" name="logo">
            <a-input
              v-model:value="formState.logo"
              :placeholder="$t('tenant.list.logoPlaceholder')"
            />
          </a-form-item>
          <a-form-item :label="$t('tenant.list.systemName')" name="systemName">
            <a-input
              v-model:value="formState.systemName"
              :placeholder="$t('tenant.list.systemNamePlaceholder')"
            />
          </a-form-item>
          <a-form-item :label="$t('tenant.list.themeColor')">
            <a-input
              v-model:value="formState.theme!.primaryColor"
              placeholder="#1677ff"
              type="color"
            />
          </a-form-item>
          <a-form-item :label="$t('tenant.list.themeMode')">
            <a-radio-group v-model:value="formState.theme!.darkMode">
              <a-radio value="auto">{{ $t('tenant.theme.auto') }}</a-radio>
              <a-radio value="light">{{ $t('tenant.theme.light') }}</a-radio>
              <a-radio value="dark">{{ $t('tenant.theme.dark') }}</a-radio>
            </a-radio-group>
          </a-form-item>
        </a-form>
      </a-tab-pane>

      <!-- Quota settings tab -->
      <a-tab-pane key="quota" :tab="$t('tenant.list.quotaSettings')">
        <a-alert
          v-if="currentPackageName"
          :message="$t('tenant.list.currentPackage', { name: currentPackageName })"
          class="mb-4"
          show-icon
          type="info"
        />
        <a-alert
          v-else
          class="mb-4"
          :message="$t('tenant.list.noPackage')"
          show-icon
          type="warning"
        />
        <a-table
          :scroll="{ x: 'max-content' }"
          :columns="quotaColumns"
          :data-source="quotaRows"
          :pagination="false"
          row-key="key"
          size="small"
        >
          <template #bodyCell="{ column, record: row }">
            <template v-if="column.dataIndex === 'labelKey'">
              {{ $t(row.labelKey) }}
            </template>
            <template v-if="column.dataIndex === 'packageDefault'">
              {{ row.packageDefault === 0 ? $t('tenant.common.unlimited') : row.packageDefault }}
            </template>
            <template v-if="column.key === 'custom'">
              <a-checkbox v-model:checked="row.customEnabled" @change="handleCustomToggle(row)" />
            </template>
            <template v-if="column.key === 'override'">
              <a-input-number
                v-model:value="row.overrideValue"
                :disabled="!row.customEnabled"
                :min="0"
                :placeholder="$t('tenant.list.valueUnlimited')"
                size="small"
                style="width: 100%"
              />
            </template>
            <template v-if="column.key === 'effective'">
              <span class="font-medium">{{ getEffectiveValue(row) }}</span>
            </template>
          </template>
        </a-table>
      </a-tab-pane>
    </a-tabs>
  </a-modal>
</template>
