<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';
import { onBeforeRouteLeave } from 'vue-router';

import { useUserStore } from '@vben/stores';

import { message, Modal } from 'ant-design-vue';

import { type ConfigApi, editConfigApi, getConfigListApi } from '#/api/system/config';
import BusinessDataView from '#/components/business-data-view.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';

import { visibleConfigGroups } from './platform-keys';

defineOptions({ name: 'ConfigManagement' });

type ConfigFieldType = 'boolean' | 'number' | 'select' | 'string' | 'textarea';

interface ConfigFieldSchema {
  defaultValue: boolean | number | string;
  key: string;
  label: string;
  options?: { label: string; value: string }[];
  sort: number;
  type: ConfigFieldType;
}

interface ConfigGroupSchema {
  fields: ConfigFieldSchema[];
  groupName: string;
  title: string;
}

const allConfigGroups = computed<ConfigGroupSchema[]>(() => [
  {
    groupName: 'basic',
    title: $t('system.texts.basicConfiguration'),
    fields: [
      {
        defaultValue: 'Vogo SaaS \u5e73\u53f0',
        key: 'site.name',
        label: $t('system.texts.platformName'),
        sort: 1,
        type: 'string',
      },
      {
        defaultValue: true,
        key: 'site.adminEntryEnabled',
        label: $t('system.texts.showAdminPortalEntry'),
        sort: 2,
        type: 'boolean',
      },
      {
        defaultValue: '/dashboard/analytics',
        key: 'tenant.defaultHomePath',
        label: $t('system.texts.defaultHomePath'),
        sort: 3,
        type: 'string',
      },
      {
        defaultValue: false,
        key: 'system.maintenance.enabled',
        label: $t('system.texts.maintenanceMode'),
        sort: 4,
        type: 'boolean',
      },
      {
        defaultValue: '\u7cfb\u7edf\u7ef4\u62a4\u4e2d，\u8bf7\u7a0d\u540e\u518d\u8bd5',
        key: 'system.maintenance.message',
        label: $t('system.texts.maintenanceMessage'),
        sort: 5,
        type: 'textarea',
      },
      {
        defaultValue: 'Asia/Shanghai',
        key: 'system.timezone',
        label: $t('system.texts.systemTimezone'),
        sort: 6,
        type: 'string',
      },
    ],
  },
  {
    groupName: 'auth',
    title: $t('system.texts.loginAuthorization'),
    fields: [
      {
        defaultValue: 120,
        key: 'auth.accessTokenExpireMinutes',
        label: $t('system.texts.accessTokenValidityInMinutes'),
        sort: 1,
        type: 'number',
      },
      {
        defaultValue: 7,
        key: 'auth.refreshTokenExpireDays',
        label: $t('system.texts.refreshTokenValidityInDays'),
        sort: 2,
        type: 'number',
      },
      {
        defaultValue: false,
        key: 'auth.singleSessionOnly',
        label: $t('system.texts.keepOnlyOneSessionPerAccount'),
        sort: 3,
        type: 'boolean',
      },
      {
        defaultValue: true,
        key: 'auth.rememberAccountEnabled',
        label: $t('system.texts.allowAccountRemembering'),
        sort: 4,
        type: 'boolean',
      },
    ],
  },
  {
    groupName: 'security',
    title: $t('system.texts.securityPolicy'),
    fields: [
      {
        defaultValue: 5,
        key: 'security.login.maxFailedAttempts',
        label: $t('system.texts.failedLoginLockThreshold'),
        sort: 1,
        type: 'number',
      },
      {
        defaultValue: 30,
        key: 'security.login.lockMinutes',
        label: $t('system.texts.accountLockDurationInMinutes'),
        sort: 2,
        type: 'number',
      },
      {
        defaultValue: true,
        key: 'security.password.forceChangeOnReset',
        label: $t('system.texts.requirePasswordChangeAfterReset'),
        sort: 3,
        type: 'boolean',
      },
      {
        defaultValue: 10,
        key: 'security.password.minLength',
        label: $t('system.texts.minimumPasswordLength'),
        sort: 4,
        type: 'number',
      },
      {
        defaultValue: true,
        key: 'security.password.requireUppercase',
        label: $t('system.texts.passwordMustContainAnUppercaseLetter'),
        sort: 5,
        type: 'boolean',
      },
      {
        defaultValue: true,
        key: 'security.password.requireLowercase',
        label: $t('system.texts.passwordMustContainALowercaseLetter'),
        sort: 6,
        type: 'boolean',
      },
      {
        defaultValue: true,
        key: 'security.password.requireNumber',
        label: $t('system.texts.passwordMustContainANumber'),
        sort: 7,
        type: 'boolean',
      },
      {
        defaultValue: true,
        key: 'security.password.requireSpecial',
        label: $t('system.texts.passwordMustContainASpecialCharacter'),
        sort: 8,
        type: 'boolean',
      },
    ],
  },
  {
    groupName: 'monitor',
    title: $t('system.texts.monitoringConfiguration'),
    fields: [
      {
        defaultValue: 1000,
        key: 'monitor.slowRequestThresholdMs',
        label: $t('system.texts.slowRequestThresholdMilliseconds'),
        sort: 1,
        type: 'number',
      },
    ],
  },
  {
    groupName: 'upload',
    title: $t('system.texts.uploadConfiguration'),
    fields: [
      {
        defaultValue: 'local',
        key: 'upload.driver',
        label: $t('system.texts.defaultStorageDriver'),
        options: [
          { label: $t('system.texts.localStorage'), value: 'local' },
          { label: 'S3', value: 's3' },
          { label: 'OSS', value: 'oss' },
        ],
        sort: 1,
        type: 'select',
      },
      {
        defaultValue: 100,
        key: 'upload.maxSizeMb',
        label: $t('system.texts.uploadSizeLimitMb'),
        sort: 2,
        type: 'number',
      },
      {
        defaultValue: '.jpg,.jpeg,.png,.gif,.pdf,.txt,.doc,.docx,.xls,.xlsx,.zip',
        key: 'upload.allowedExt',
        label: $t('system.texts.allowedFileExtensions'),
        sort: 3,
        type: 'textarea',
      },
      {
        defaultValue: 300,
        key: 'upload.signUrlExpireSeconds',
        label: $t('system.texts.signedUrlValidityInSeconds'),
        sort: 4,
        type: 'number',
      },
      {
        defaultValue: './resource/upload',
        key: 'upload.localPath',
        label: $t('system.texts.localStorageDirectory'),
        sort: 5,
        type: 'string',
      },
    ],
  },
  {
    groupName: 'object-storage',
    title: $t('system.texts.objectStorage'),
    fields: [
      {
        defaultValue: '',
        key: 'upload.s3.endpoint',
        label: 'S3 Endpoint',
        sort: 1,
        type: 'string',
      },
      {
        defaultValue: '',
        key: 'upload.s3.bucket',
        label: 'S3 Bucket',
        sort: 2,
        type: 'string',
      },
      {
        defaultValue: 'us-east-1',
        key: 'upload.s3.region',
        label: 'S3 Region',
        sort: 3,
        type: 'string',
      },
      {
        defaultValue: '',
        key: 'upload.s3.publicBaseUrl',
        label: $t('system.texts.s3PublicAccessDomain'),
        sort: 4,
        type: 'string',
      },
      {
        defaultValue: '',
        key: 'upload.oss.endpoint',
        label: 'OSS Endpoint',
        sort: 5,
        type: 'string',
      },
      {
        defaultValue: '',
        key: 'upload.oss.bucket',
        label: 'OSS Bucket',
        sort: 6,
        type: 'string',
      },
      {
        defaultValue: '',
        key: 'upload.oss.publicBaseUrl',
        label: $t('system.texts.ossPublicAccessDomain'),
        sort: 7,
        type: 'string',
      },
    ],
  },
  {
    groupName: 'audit',
    title: $t('system.texts.auditConfiguration'),
    fields: [
      {
        defaultValue: 'auth,user,role,menu,dept,post,dict,config,attachment,cron,notice,member,cms',
        key: 'sys.log.module',
        label: $t('system.texts.operationLogModules'),
        sort: 1,
        type: 'textarea',
      },
      {
        defaultValue: 180,
        key: 'audit.loginLog.retentionDays',
        label: $t('system.texts.loginLogRetentionDays'),
        sort: 2,
        type: 'number',
      },
      {
        defaultValue: 180,
        key: 'audit.operLog.retentionDays',
        label: $t('system.texts.operationLogRetentionDays'),
        sort: 3,
        type: 'number',
      },
      {
        defaultValue: 180,
        key: 'audit.cronLog.retentionDays',
        label: $t('system.texts.scheduledTaskLogRetentionDays'),
        sort: 4,
        type: 'number',
      },
      {
        defaultValue: 180,
        key: 'audit.memberLoginLog.retentionDays',
        label: $t('system.texts.memberLoginLogRetentionDays'),
        sort: 5,
        type: 'number',
      },
      {
        defaultValue: 180,
        key: 'audit.smsSendLog.retentionDays',
        label: $t('system.texts.smsSendLogRetentionDays'),
        sort: 6,
        type: 'number',
      },
      {
        defaultValue: 30,
        key: 'audit.queue.retentionDays',
        label: $t('system.texts.completedQueueRetentionDays'),
        sort: 7,
        type: 'number',
      },
      {
        defaultValue: 7,
        key: 'audit.configInstance.retentionDays',
        label: $t('system.texts.offlineConfigInstanceRetentionDays'),
        sort: 8,
        type: 'number',
      },
      {
        defaultValue: 365,
        key: 'audit.packageSync.retentionDays',
        label: $t('system.texts.packageSyncHistoryRetentionDays'),
        sort: 9,
        type: 'number',
      },
    ],
  },
]);

const userStore = useUserStore();
const isPlatformTenant = computed(() => userStore.userInfo?.tenantId === 'default');
const configGroups = computed(() =>
  visibleConfigGroups(allConfigGroups.value, isPlatformTenant.value),
);

const loading = ref(false);
const savingAll = ref(false);
const activeGroupKey = ref(configGroups.value[0]?.groupName ?? '');
const configItems = ref<Record<string, ConfigApi.Item>>({});
const savedState = ref<Record<string, boolean | number | string>>({});
const formState = reactive<Record<string, boolean | number | string>>({});

const activeGroup = computed<ConfigGroupSchema>(
  () =>
    configGroups.value.find((group) => group.groupName === activeGroupKey.value) ??
    configGroups.value[0]!,
);

const allFields = computed(() => configGroups.value.flatMap((group) => group.fields));

const isDirty = computed(() =>
  allFields.value.some(
    (field) =>
      serializeValue(field) !==
      serializeFieldValue(field, savedState.value[field.key] ?? field.defaultValue),
  ),
);

function fieldValue(field: ConfigFieldSchema) {
  return formState[field.key] ?? field.defaultValue;
}

function normalizeValue(field: ConfigFieldSchema, value: string) {
  if (field.type === 'boolean') {
    return value === 'true';
  }
  if (field.type === 'number') {
    const parsed = Number(value);
    return Number.isFinite(parsed) ? parsed : field.defaultValue;
  }
  return value || field.defaultValue;
}

function serializeFieldValue(field: ConfigFieldSchema, value: boolean | number | string) {
  if (field.type === 'boolean') {
    return value ? 'true' : 'false';
  }
  return String(value ?? '');
}

function serializeValue(field: ConfigFieldSchema) {
  return serializeFieldValue(field, formState[field.key] ?? field.defaultValue);
}

function setFieldValue(field: ConfigFieldSchema, value: boolean | number | string) {
  formState[field.key] = value;
}

function resetDefaults() {
  for (const group of configGroups.value) {
    for (const field of group.fields) {
      formState[field.key] = field.defaultValue;
    }
  }
}

function snapshotFormState() {
  const snapshot: Record<string, boolean | number | string> = {};
  for (const field of allFields.value) {
    snapshot[field.key] = formState[field.key] ?? field.defaultValue;
  }
  return snapshot;
}

function markSaved() {
  savedState.value = snapshotFormState();
}

function resetLocalChanges() {
  for (const field of allFields.value) {
    formState[field.key] = savedState.value[field.key] ?? field.defaultValue;
  }
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getConfigListApi({ page: 1, pageSize: 100 });
    const itemMap: Record<string, ConfigApi.Item> = {};
    for (const item of data.items) {
      itemMap[item.key] = item;
    }
    configItems.value = itemMap;

    resetDefaults();
    for (const group of configGroups.value) {
      for (const field of group.fields) {
        const item = itemMap[field.key];
        if (item) {
          formState[field.key] = normalizeValue(field, item.value);
        }
      }
    }
    markSaved();
  } finally {
    loading.value = false;
  }
}

async function saveGroup(group: ConfigGroupSchema) {
  for (const field of group.fields) {
    const item = configItems.value[field.key];
    await editConfigApi({
      groupName: group.groupName,
      id: item?.id,
      key: field.key,
      name: field.label,
      remark: item?.remark ?? '',
      sort: field.sort,
      status: item?.status ?? 1,
      type: field.type,
      value: serializeValue(field),
    });
  }
}

async function saveAllGroups() {
  savingAll.value = true;
  try {
    for (const group of configGroups.value) {
      await saveGroup(group);
    }
    message.success($t('system.texts.savedSuccessfully'));
    await loadData();
  } finally {
    savingAll.value = false;
  }
}

function confirmDiscardChanges(onOk: () => void) {
  if (!isDirty.value) {
    onOk();
    return;
  }
  Modal.confirm({
    cancelText: $t('system.texts.continueEditing'),
    content: $t(
      'system.texts.unsavedChangesWillBeLostAfterLeavingSaveFirstOrConfirmThatYouWantToLeave',
    ),
    okText: $t('system.texts.leave'),
    onOk,
    title: $t('system.texts.thereAreUnsavedChanges'),
  });
}

function handleReload() {
  confirmDiscardChanges(() => {
    loadData();
  });
}

function handleBeforeUnload(event: BeforeUnloadEvent) {
  if (!isDirty.value) {
    return;
  }
  event.preventDefault();
  event.returnValue = '';
}

onMounted(() => {
  loadData();
  window.addEventListener('beforeunload', handleBeforeUnload);
});

onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', handleBeforeUnload);
});

onBeforeRouteLeave((_to, _from, next) => {
  if (!isDirty.value) {
    next();
    return;
  }
  Modal.confirm({
    cancelText: $t('system.texts.continueEditing'),
    content: $t(
      'system.texts.unsavedChangesWillBeLostAfterLeavingSaveFirstOrConfirmThatYouWantToLeave',
    ),
    okText: $t('system.texts.leave'),
    onCancel: () => next(false),
    onOk: () => next(),
    title: $t('system.texts.thereAreUnsavedChanges'),
  });
});

useFieldAccess('system:config');
</script>

<template>
  <BusinessDataView
    :title="$t('navigation.ConfigManagement')"
    resource="system:config"
    @restored="loadData"
  >
    <div class="system-config-page px-5 py-4">
      <a-alert
        class="mb-3"
        :message="
          $t(
            'system.texts.systemConfigurationAffectsPlatformBehaviorConfirmEachSettingBeforeSaving',
          )
        "
        show-icon
        type="info"
      />

      <div class="system-config-panel">
        <div class="system-config-toolbar">
          <div class="system-config-tabs">
            <button
              v-for="group in configGroups"
              :key="group.groupName"
              :class="{ 'is-active': activeGroupKey === group.groupName }"
              class="system-config-tab"
              type="button"
              @click="activeGroupKey = group.groupName"
            >
              {{ group.title }}
            </button>
          </div>

          <a-space>
            <a-button :loading="loading" @click="handleReload">
              {{ $t('system.texts.refresh') }}
            </a-button>
            <a-button
              v-access:code="'system:config:edit'"
              :disabled="!isDirty"
              :loading="savingAll"
              type="primary"
              @click="saveAllGroups"
            >
              {{ $t('system.texts.save') }}
            </a-button>
          </a-space>
        </div>

        <a-alert v-if="isDirty" class="system-config-dirty-alert" show-icon type="warning">
          <template #message>{{ $t('system.texts.thereAreUnsavedChanges') }}</template>
          <template #description>
            {{
              $t('system.texts.unsavedChangesWillBeLostAfterLeavingSaveOrDiscardTheChangesFirst')
            }}
          </template>
          <template #action>
            <a-space>
              <a-button size="small" @click="resetLocalChanges">
                {{ $t('system.texts.discardChanges') }}
              </a-button>
              <a-button
                v-access:code="'system:config:edit'"
                :loading="savingAll"
                size="small"
                type="primary"
                @click="saveAllGroups"
              >
                {{ $t('system.texts.save') }}
              </a-button>
            </a-space>
          </template>
        </a-alert>

        <a-spin :spinning="loading">
          <a-form :key="activeGroup.groupName" class="system-config-form" layout="vertical">
            <a-form-item v-for="field in activeGroup.fields" :key="field.key" :label="field.label">
              <a-switch
                v-if="field.type === 'boolean'"
                :checked="Boolean(fieldValue(field))"
                :checked-children="$t('system.texts.enabled')"
                :un-checked-children="$t('system.texts.disabled')"
                @change="(checked: boolean) => setFieldValue(field, checked)"
              />
              <a-input-number
                v-else-if="field.type === 'number'"
                :min="0"
                :value="Number(fieldValue(field))"
                class="w-full"
                @change="(value: number | null) => setFieldValue(field, value ?? 0)"
              />
              <a-select
                v-else-if="field.type === 'select'"
                :options="field.options"
                :value="String(fieldValue(field))"
                @change="(value: string) => setFieldValue(field, value)"
              />
              <a-textarea
                v-else-if="field.type === 'textarea'"
                :rows="4"
                :value="String(fieldValue(field))"
                @change="
                  (event: Event) =>
                    setFieldValue(field, (event.target as HTMLTextAreaElement).value)
                "
              />
              <a-input
                v-else
                :value="String(fieldValue(field))"
                @change="
                  (event: Event) => setFieldValue(field, (event.target as HTMLInputElement).value)
                "
              />
            </a-form-item>
          </a-form>
        </a-spin>
      </div>
    </div>
  </BusinessDataView>
</template>

<style scoped>
.system-config-panel {
  overflow: hidden;
  color: hsl(var(--card-foreground));
  background: hsl(var(--card));
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
}

.system-config-toolbar {
  display: flex;
  gap: 12px;
  align-items: center;
  justify-content: space-between;
  min-height: 48px;
  padding: 0 12px;
  border-bottom: 1px solid hsl(var(--border));
}

.system-config-dirty-alert {
  border-right: 0;
  border-left: 0;
  border-radius: 0;
}

.system-config-tabs {
  display: flex;
  align-items: center;
  min-width: 0;
  overflow-x: auto;
}

.system-config-tab {
  height: 48px;
  padding: 0 12px;
  color: hsl(var(--muted-foreground));
  white-space: nowrap;
  cursor: pointer;
  background: transparent;
  border: 0;
  border-bottom: 2px solid transparent;
}

.system-config-tab:hover {
  color: hsl(var(--foreground));
}

.system-config-tab.is-active {
  font-weight: 500;
  color: hsl(var(--primary));
  border-bottom-color: hsl(var(--primary));
}

.system-config-form {
  padding: 16px;
}

.system-config-form :deep(.ant-form-item) {
  margin-bottom: 18px;
}

.system-config-form :deep(.ant-input-number),
.system-config-form :deep(.ant-select) {
  width: 100%;
}
</style>
