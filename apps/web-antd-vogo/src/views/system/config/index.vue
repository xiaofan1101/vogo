<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';
import { onBeforeRouteLeave } from 'vue-router';

import { message, Modal } from 'ant-design-vue';

import { type ConfigApi, getConfigSettingsApi, saveConfigSettingsApi } from '#/api/system/config';
import { getStorageConfigListApi, type StorageConfigApi } from '#/api/system/storage-config';
import BusinessDataView from '#/components/business-data-view.vue';
import LockScreenImagePicker from '#/components/lock-screen-image-picker.vue';
import { $t } from '#/locales';

import { isPreviewableImage } from '../../cms/site/section-schema';
import ConfigChanges from './changes.vue';
import ChecklistEditor from './checklist-editor.vue';
import { configGroupTitle, configHint, configLabel, configOptionLabel } from './config-labels';
import ExtensionsEditor from './extensions-editor.vue';
import IpAllowlistEditor from './ip-allowlist-editor.vue';
import MarkdownSettingEditor from './markdown-setting-editor.vue';
import ObservabilityStatus from './observability-status.vue';
import { matchesTimezone, timezoneOptions, withTimezone } from './timezone-options';

defineOptions({ name: 'ConfigManagement' });

interface ConfigGroup {
  group: string;
  items: ConfigApi.Setting[];
  title: string;
}

// 颜色选择器不能为空；没有设置颜色时显示默认主色，保存时仍为空。
const DEFAULT_PICKER_COLOR = '#1677ff';

const SOURCE_TAGS: Record<ConfigApi.Source, { color: string; text: string }> = {
  custom: { color: 'blue', text: 'system.texts.customized' },
  default: { color: 'default', text: 'system.texts.defaultValue' },
  platform: { color: 'green', text: 'system.texts.inheritedFromPlatform' },
};

const loading = ref(false);
const changesOpen = ref(false);
const savingAll = ref(false);
const settings = ref<ConfigApi.Setting[]>([]);
const observability = ref<ConfigApi.ObservabilityStatus | null>(null);
// 服务端识别到的当前请求 IP，IP 白名单编辑时提示它在不在名单里。
const clientIp = ref('');
// IP 白名单里有填错的条目时不能保存；服务端返回的已保存值总是有效的，重新加载或放弃修改时清除。
const allowlistInvalid = ref(false);
const storageConfigs = ref<StorageConfigApi.Item[]>([]);
// 时区列表约 400 项，打开页面时算一次；已保存的时区不在列表里时由 withTimezone 补上。
const timezoneChoices = timezoneOptions();

// 存储配置类的配置项（租户备份存放位置）只能选启用的对象存储；空值是只存本地目录。
// 当前选中的配置即使已停用或不在列表里也列出来，避免下拉框只显示一个 ID。
function storageConfigOptions(current: string) {
  const options = storageConfigs.value
    .filter((item) => item.driver !== 'local' && (item.status === 1 || item.id === current))
    .map((item) => ({ label: `${item.name}（${item.driver}）`, value: item.id }));
  if (current && !options.some((option) => option.value === current)) {
    options.push({ label: current, value: current });
  }
  return [{ label: $t('system.texts.backupStorageLocalDirectory'), value: '' }, ...options];
}

async function loadStorageConfigs() {
  if (!settings.value.some((item) => item.kind === 'storage-config')) return;
  try {
    storageConfigs.value = (await getStorageConfigListApi()).items;
  } catch {
    // 没有查看存储配置的权限时只显示当前值，不影响页面其他配置。
    storageConfigs.value = [];
  }
}
const activeGroupKey = ref('');
const savedState = ref<Record<string, string>>({});
const formState = reactive<Record<string, string>>({});

// 分组顺序沿用服务端返回的配置顺序。
const configGroups = computed<ConfigGroup[]>(() => {
  const groups: ConfigGroup[] = [];
  for (const item of settings.value) {
    let group = groups.find((entry) => entry.group === item.group);
    if (!group) {
      group = { group: item.group, items: [], title: configGroupTitle(item.group) };
      groups.push(group);
    }
    group.items.push(item);
  }
  return groups;
});

const activeGroup = computed(
  () =>
    configGroups.value.find((group) => group.group === activeGroupKey.value) ??
    configGroups.value[0],
);

const changedValues = computed(() =>
  Object.fromEntries(
    settings.value
      .filter((item) => formState[item.key] !== savedState.value[item.key])
      .map((item) => [item.key, formState[item.key] ?? '']),
  ),
);

const isDirty = computed(() => Object.keys(changedValues.value).length > 0);

// 平台开启了病毒扫描、扫描上限却小于上传大小上限时，超过扫描上限的文件都传不上去；只提醒，不拦截保存。
const antivirusSizeWarning = computed(() => {
  if (formState['upload.antivirus.enabled'] !== 'true') return '';
  const scan = Number(formState['upload.antivirus.maxSizeMb']);
  const upload = Number(formState['upload.maxSizeMb']);
  if (!scan || !upload || scan >= upload) return '';
  return $t('system.texts.antivirusSizeBelowUploadLimit', { scan, upload });
});

const SECRET_TAGS = {
  set: { color: 'blue', text: 'system.texts.secretConfigured' },
  unset: { color: 'default', text: 'system.texts.secretNotSet' },
};

function sourceTag(item: ConfigApi.Setting) {
  if (item.kind === 'secret') {
    return item.secretSet ? SECRET_TAGS.set : SECRET_TAGS.unset;
  }
  return SOURCE_TAGS[item.source];
}

function restoreLabel(item: ConfigApi.Setting): string {
  if (item.kind === 'secret') return 'system.texts.clearSecret';
  return item.inherit ? 'system.texts.restoreInheritance' : 'system.texts.restoreDefault';
}

function restoreConfirm(item: ConfigApi.Setting): string {
  if (item.kind === 'secret') return 'system.texts.clearSecretConfirm';
  return item.inherit
    ? 'system.texts.restoreInheritanceConfirm'
    : 'system.texts.restoreDefaultConfirm';
}

function resetLocalChanges() {
  Object.assign(formState, savedState.value);
  allowlistInvalid.value = false;
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getConfigSettingsApi();
    settings.value = data.items;
    observability.value = data.observability ?? null;
    clientIp.value = data.clientIp ?? '';
    await loadStorageConfigs();
    savedState.value = Object.fromEntries(data.items.map((item) => [item.key, item.value]));
    resetLocalChanges();
    if (!configGroups.value.some((group) => group.group === activeGroupKey.value)) {
      activeGroupKey.value = configGroups.value[0]?.group ?? '';
    }
  } finally {
    loading.value = false;
  }
}

async function saveAllGroups() {
  if (allowlistInvalid.value) {
    message.error($t('system.texts.ipAllowlistHasErrors'));
    return;
  }
  savingAll.value = true;
  try {
    await saveConfigSettingsApi({ reset: [], values: changedValues.value });
    message.success($t('system.texts.savedSuccessfully'));
    await loadData();
  } finally {
    savingAll.value = false;
  }
}

function restoreSetting(item: ConfigApi.Setting) {
  Modal.confirm({
    content: $t(restoreConfirm(item)),
    title: configLabel(item.key, item.name),
    async onOk() {
      // 只恢复这一项；其他还没保存的修改在重新加载后放回表单。
      const pending = Object.fromEntries(
        Object.entries(changedValues.value).filter(([key]) => key !== item.key),
      );
      await saveConfigSettingsApi({ reset: [item.key], values: {} });
      message.success($t('system.texts.savedSuccessfully'));
      await loadData();
      Object.assign(formState, pending);
    },
  });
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
</script>

<template>
  <BusinessDataView :title="$t('navigation.ConfigManagement')">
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
              :key="group.group"
              :class="{ 'is-active': activeGroup?.group === group.group }"
              class="system-config-tab"
              type="button"
              @click="activeGroupKey = group.group"
            >
              {{ group.title }}
            </button>
          </div>

          <!-- 未保存提示放在工具栏里，出现和消失都不改变下方表单的位置。 -->
          <a-space>
            <template v-if="isDirty">
              <a-tooltip
                :title="
                  $t(
                    'system.texts.unsavedChangesWillBeLostAfterLeavingSaveOrDiscardTheChangesFirst',
                  )
                "
              >
                <span class="system-config-dirty">{{
                  $t('system.texts.thereAreUnsavedChanges')
                }}</span>
              </a-tooltip>
              <a-button @click="resetLocalChanges">
                {{ $t('system.texts.discardChanges') }}
              </a-button>
            </template>
            <a-button :loading="loading" @click="handleReload">
              {{ $t('system.texts.refresh') }}
            </a-button>
            <a-button @click="changesOpen = true">
              {{ $t('system.texts.configChanges') }}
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

        <a-spin :spinning="loading">
          <a-form
            v-if="activeGroup"
            :key="activeGroup.group"
            class="system-config-form"
            layout="vertical"
          >
            <ObservabilityStatus
              v-if="activeGroup.group === 'monitor' && observability"
              :status="observability"
            />
            <a-alert
              v-if="activeGroup.group === 'upload' && antivirusSizeWarning"
              class="mb-4"
              data-test="antivirus-size-warning"
              :message="antivirusSizeWarning"
              show-icon
              type="warning"
            />
            <a-form-item
              v-for="item in activeGroup.items"
              :key="item.key"
              :class="{ 'system-config-section-item': item.kind === 'markdown' }"
              :extra="configHint(item)"
            >
              <template #label>
                <!-- 标题渲染在没有 for 的 label 里，点标题文字或来源标签时浏览器会转为点击里面的恢复按钮；阻止 label 的这个默认行为，恢复按钮自己的点击不受影响。 -->
                <span
                  class="system-config-label"
                  :class="{ 'system-config-label--section': item.kind === 'markdown' }"
                  @click.prevent
                >
                  {{ configLabel(item.key, item.name) }}
                  <a-tag :color="sourceTag(item).color">{{ $t(sourceTag(item).text) }}</a-tag>
                  <a-button
                    v-if="item.source === 'custom' && !item.locked"
                    v-access:code="'system:config:edit'"
                    data-test="restore-setting"
                    size="small"
                    type="link"
                    @click="restoreSetting(item)"
                  >
                    {{ $t(restoreLabel(item)) }}
                  </a-button>
                </span>
              </template>
              <a-switch
                v-if="item.kind === 'boolean'"
                :checked="formState[item.key] === 'true'"
                :checked-children="$t('system.texts.enabled')"
                :disabled="item.locked || item.limit === 'min'"
                :un-checked-children="$t('system.texts.disabled')"
                @change="(checked: boolean) => (formState[item.key] = String(checked))"
              />
              <a-input-number
                v-else-if="item.kind === 'number'"
                :disabled="item.locked"
                :max="item.max"
                :min="item.min"
                :precision="0"
                :value="Number(formState[item.key])"
                class="w-full"
                @change="
                  (value: null | number) => (formState[item.key] = String(value ?? item.min))
                "
              />
              <a-select
                v-else-if="item.kind === 'select'"
                :disabled="item.locked"
                :options="
                  item.options.map((value) => ({
                    label: configOptionLabel(item.key, value),
                    value,
                  }))
                "
                :value="formState[item.key]"
                @change="(value: string) => (formState[item.key] = value)"
              />
              <a-select
                v-else-if="item.kind === 'storage-config'"
                :disabled="item.locked"
                :options="storageConfigOptions(formState[item.key] ?? '')"
                :value="formState[item.key] ?? ''"
                @change="(value: string) => (formState[item.key] = value)"
              />
              <a-select
                v-else-if="item.kind === 'timezone'"
                :disabled="item.locked"
                :filter-option="matchesTimezone"
                :options="withTimezone(timezoneChoices, formState[item.key] ?? '')"
                :value="formState[item.key]"
                show-search
                @change="(value: string) => (formState[item.key] = value)"
              />
              <ExtensionsEditor
                v-else-if="item.kind === 'extensions'"
                v-model:value="formState[item.key]"
                :allowed="item.limit === 'subset' ? item.platformValue : undefined"
                :disabled="item.locked"
                :suggestions="item.defaultValue"
              />
              <ChecklistEditor
                v-else-if="item.kind === 'multi-select'"
                v-model:value="formState[item.key]"
                :disabled="item.locked"
                :label="(option: string) => configOptionLabel(item.key, option)"
                :options="item.options"
              />
              <IpAllowlistEditor
                v-else-if="item.kind === 'ip-allowlist'"
                v-model:value="formState[item.key]"
                :client-ip="clientIp"
                :disabled="item.locked"
                @update:invalid="(invalid: boolean) => (allowlistInvalid = invalid)"
              />
              <!-- 密文只显示是否设置；输入的新值保存后替换，留空不提交。 -->
              <a-input-password
                v-else-if="item.kind === 'secret'"
                v-model:value="formState[item.key]"
                autocomplete="new-password"
                :disabled="item.locked"
                :placeholder="
                  $t(
                    item.secretSet
                      ? 'system.texts.secretSetPlaceholder'
                      : 'system.texts.secretNotSetPlaceholder',
                  )
                "
              />
              <a-textarea
                v-else-if="item.kind === 'textarea'"
                v-model:value="formState[item.key]"
                :disabled="item.locked"
                :rows="4"
              />
              <MarkdownSettingEditor
                v-else-if="item.kind === 'markdown'"
                v-model:value="formState[item.key]"
                :disabled="item.locked"
              />
              <div v-else-if="item.kind === 'image'" class="system-config-inline">
                <a-input
                  v-model:value="formState[item.key]"
                  :disabled="item.locked"
                  :maxlength="512"
                  allow-clear
                />
                <img
                  v-if="isPreviewableImage(formState[item.key] ?? '')"
                  alt=""
                  class="system-config-image"
                  :src="formState[item.key]!.trim()"
                />
              </div>
              <LockScreenImagePicker
                v-else-if="item.kind === 'gallery-image'"
                :disabled="item.locked"
                :model-value="formState[item.key]"
                @update:model-value="(value: string) => (formState[item.key] = value)"
              />
              <div v-else-if="item.kind === 'color'" class="system-config-inline">
                <input
                  :aria-label="configLabel(item.key, item.name)"
                  :disabled="item.locked"
                  :value="formState[item.key] || DEFAULT_PICKER_COLOR"
                  class="system-config-color"
                  type="color"
                  @input="
                    (event) => (formState[item.key] = (event.target as HTMLInputElement).value)
                  "
                />
                <a-input
                  v-model:value="formState[item.key]"
                  :disabled="item.locked"
                  allow-clear
                  placeholder="#RRGGBB"
                />
              </div>
              <a-input v-else v-model:value="formState[item.key]" :disabled="item.locked" />
            </a-form-item>
          </a-form>
        </a-spin>
      </div>
    </div>
    <ConfigChanges v-model:open="changesOpen" :settings="settings" />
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

.system-config-dirty {
  display: inline-flex;
  gap: 6px;
  align-items: center;
  color: hsl(var(--warning));
  white-space: nowrap;
  cursor: default;
}

.system-config-dirty::before {
  width: 6px;
  height: 6px;
  content: '';
  background: currentcolor;
  border-radius: 50%;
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

.system-config-inline {
  display: flex;
  gap: 8px;
  align-items: center;
}

.system-config-image {
  flex: none;
  width: 56px;
  height: 36px;
  object-fit: contain;
  border: 1px solid hsl(var(--border));
  border-radius: 4px;
}

.system-config-color {
  flex: none;
  width: 40px;
  height: 32px;
  padding: 2px;
  cursor: pointer;
  background: transparent;
  border: 1px solid hsl(var(--border));
  border-radius: 6px;
}

.system-config-label {
  display: inline-flex;
  gap: 8px;
  align-items: center;
}

/* Markdown 正文（用户协议、隐私政策）各是一大块内容：名称按分区标题显示，和编辑、预览小标题及说明文字区分开。 */
.system-config-label--section {
  font-size: 16px;
  font-weight: 600;
  color: hsl(var(--foreground));
}

.system-config-form :deep(.ant-form-item.system-config-section-item) {
  margin-bottom: 32px;
}

.system-config-form :deep(.ant-input-number),
.system-config-form :deep(.ant-select) {
  width: 100%;
}
</style>
