<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';
import { onBeforeRouteLeave } from 'vue-router';

import { message, Modal } from 'ant-design-vue';

import { type ConfigApi, editConfigApi, getConfigListApi } from '#/api/system/config';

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

const configGroups: ConfigGroupSchema[] = [
  {
    groupName: 'basic',
    title: '基础配置',
    fields: [
      {
        defaultValue: 'Vogo SaaS 平台',
        key: 'site.name',
        label: '平台名称',
        sort: 1,
        type: 'string',
      },
      {
        defaultValue: true,
        key: 'site.adminEntryEnabled',
        label: '显示后台入口',
        sort: 2,
        type: 'boolean',
      },
      {
        defaultValue: '/dashboard/analytics',
        key: 'tenant.defaultHomePath',
        label: '默认首页路径',
        sort: 3,
        type: 'string',
      },
      {
        defaultValue: false,
        key: 'system.maintenance.enabled',
        label: '维护模式',
        sort: 4,
        type: 'boolean',
      },
      {
        defaultValue: '系统维护中，请稍后再试',
        key: 'system.maintenance.message',
        label: '维护提示文案',
        sort: 5,
        type: 'textarea',
      },
      {
        defaultValue: 'Asia/Shanghai',
        key: 'system.timezone',
        label: '系统时区',
        sort: 6,
        type: 'string',
      },
    ],
  },
  {
    groupName: 'auth',
    title: '登录授权',
    fields: [
      {
        defaultValue: 120,
        key: 'auth.accessTokenExpireMinutes',
        label: '访问令牌有效分钟数',
        sort: 1,
        type: 'number',
      },
      {
        defaultValue: 7,
        key: 'auth.refreshTokenExpireDays',
        label: '刷新令牌有效天数',
        sort: 2,
        type: 'number',
      },
      {
        defaultValue: false,
        key: 'auth.singleSessionOnly',
        label: '单账号仅保留一个会话',
        sort: 3,
        type: 'boolean',
      },
      {
        defaultValue: true,
        key: 'auth.rememberAccountEnabled',
        label: '允许记住账号',
        sort: 4,
        type: 'boolean',
      },
    ],
  },
  {
    groupName: 'security',
    title: '安全策略',
    fields: [
      {
        defaultValue: 5,
        key: 'security.login.maxFailedAttempts',
        label: '登录失败锁定次数',
        sort: 1,
        type: 'number',
      },
      {
        defaultValue: 30,
        key: 'security.login.lockMinutes',
        label: '账号锁定分钟数',
        sort: 2,
        type: 'number',
      },
      {
        defaultValue: true,
        key: 'security.password.forceChangeOnReset',
        label: '重置后强制改密',
        sort: 3,
        type: 'boolean',
      },
      {
        defaultValue: 10,
        key: 'security.password.minLength',
        label: '密码最小长度',
        sort: 4,
        type: 'number',
      },
      {
        defaultValue: true,
        key: 'security.password.requireUppercase',
        label: '密码包含大写字母',
        sort: 5,
        type: 'boolean',
      },
      {
        defaultValue: true,
        key: 'security.password.requireLowercase',
        label: '密码包含小写字母',
        sort: 6,
        type: 'boolean',
      },
      {
        defaultValue: true,
        key: 'security.password.requireNumber',
        label: '密码包含数字',
        sort: 7,
        type: 'boolean',
      },
      {
        defaultValue: true,
        key: 'security.password.requireSpecial',
        label: '密码包含特殊字符',
        sort: 8,
        type: 'boolean',
      },
    ],
  },
  {
    groupName: 'monitor',
    title: '监控配置',
    fields: [
      {
        defaultValue: 1000,
        key: 'monitor.slowRequestThresholdMs',
        label: '慢请求阈值（毫秒）',
        sort: 1,
        type: 'number',
      },
    ],
  },
  {
    groupName: 'upload',
    title: '上传配置',
    fields: [
      {
        defaultValue: 'local',
        key: 'upload.driver',
        label: '默认存储驱动',
        options: [
          { label: '本地存储', value: 'local' },
          { label: 'S3', value: 's3' },
          { label: 'OSS', value: 'oss' },
        ],
        sort: 1,
        type: 'select',
      },
      {
        defaultValue: 100,
        key: 'upload.maxSizeMb',
        label: '上传大小上限 MB',
        sort: 2,
        type: 'number',
      },
      {
        defaultValue: '.jpg,.jpeg,.png,.gif,.pdf,.txt,.doc,.docx,.xls,.xlsx,.zip',
        key: 'upload.allowedExt',
        label: '允许文件后缀',
        sort: 3,
        type: 'textarea',
      },
      {
        defaultValue: 300,
        key: 'upload.signUrlExpireSeconds',
        label: '签名链接有效秒数',
        sort: 4,
        type: 'number',
      },
      {
        defaultValue: './resource/upload',
        key: 'upload.localPath',
        label: '本地存储目录',
        sort: 5,
        type: 'string',
      },
      {
        defaultValue: '/api/v1/upload',
        key: 'upload.publicPrefix',
        label: '本地访问前缀',
        sort: 6,
        type: 'string',
      },
    ],
  },
  {
    groupName: 'object-storage',
    title: '对象存储',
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
        label: 'S3 公开访问域名',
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
        label: 'OSS 公开访问域名',
        sort: 7,
        type: 'string',
      },
    ],
  },
  {
    groupName: 'audit',
    title: '审计配置',
    fields: [
      {
        defaultValue: 'auth,user,role,menu,dept,post,dict,config,attachment,cron,notice,member,cms',
        key: 'sys.log.module',
        label: '操作日志模块',
        sort: 1,
        type: 'textarea',
      },
      {
        defaultValue: 180,
        key: 'audit.loginLog.retentionDays',
        label: '登录日志保留天数',
        sort: 2,
        type: 'number',
      },
      {
        defaultValue: 180,
        key: 'audit.operLog.retentionDays',
        label: '操作日志保留天数',
        sort: 3,
        type: 'number',
      },
      {
        defaultValue: 180,
        key: 'audit.cronLog.retentionDays',
        label: '任务日志保留天数',
        sort: 4,
        type: 'number',
      },
    ],
  },
];

const loading = ref(false);
const savingAll = ref(false);
const activeGroupKey = ref(configGroups[0]?.groupName ?? '');
const configItems = ref<Record<string, ConfigApi.Item>>({});
const savedState = ref<Record<string, boolean | number | string>>({});
const formState = reactive<Record<string, boolean | number | string>>({});

const activeGroup = computed<ConfigGroupSchema>(
  () => configGroups.find((group) => group.groupName === activeGroupKey.value) ?? configGroups[0]!,
);

const allFields = computed(() => configGroups.flatMap((group) => group.fields));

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
  for (const group of configGroups) {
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
    for (const group of configGroups) {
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
    for (const group of configGroups) {
      await saveGroup(group);
    }
    message.success('保存成功');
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
    cancelText: '继续编辑',
    content: '离开后未保存修改将失效。你可以先保存，或确认离开。',
    okText: '离开',
    onOk,
    title: '有未保存的修改',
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
    cancelText: '继续编辑',
    content: '离开后未保存修改将失效。你可以先保存，或确认离开。',
    okText: '离开',
    onCancel: () => next(false),
    onOk: () => next(),
    title: '有未保存的修改',
  });
});
</script>

<template>
  <div class="system-config-page p-4">
    <a-alert class="mb-3" show-icon type="info">
      <template #message>使用须知</template>
      <template #description>
        系统配置会影响平台运行行为，保存前请确认配置项含义；部分配置需要相关业务链路刷新后生效。
      </template>
    </a-alert>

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
          <a-button :loading="loading" @click="handleReload">刷新</a-button>
          <a-button :disabled="!isDirty" :loading="savingAll" type="primary" @click="saveAllGroups">
            保存
          </a-button>
        </a-space>
      </div>

      <a-alert v-if="isDirty" class="system-config-dirty-alert" show-icon type="warning">
        <template #message>有未保存的修改</template>
        <template #description> 离开后未保存修改将失效。请先保存，或者放弃本次修改。 </template>
        <template #action>
          <a-space>
            <a-button size="small" @click="resetLocalChanges">放弃修改</a-button>
            <a-button :loading="savingAll" size="small" type="primary" @click="saveAllGroups">
              保存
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
              checked-children="启用"
              un-checked-children="停用"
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
                (event: Event) => setFieldValue(field, (event.target as HTMLTextAreaElement).value)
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
