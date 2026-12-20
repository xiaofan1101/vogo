<script lang="ts" setup>
import type { ConfigApi } from '#/api/system/config';
import type { StorageConfigApi } from '#/api/system/storage-config';

import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';
import { onBeforeRouteLeave } from 'vue-router';

import { message, Modal } from 'ant-design-vue';

import {
  getConfigSettingsApi,
  getSecuritySettingsApi,
  updateConfigSettingsApi,
  updateSecuritySettingsApi,
} from '#/api/system/config';
import { getStorageConfigListApi } from '#/api/system/storage-config';
import BusinessDataView from '#/components/business-data-view.vue';
import LockScreenImagePicker from '#/components/lock-screen-image-picker.vue';
import { $t } from '#/locales';
import { withNote } from '#/utils/list-text';
import { matchesTimezone, timezoneOptions, withTimezone } from '#/utils/timezone-options';

import { isPreviewableImage } from '../../cms/site/section-schema';
import ConfigChanges from './changes.vue';
import ChecklistEditor from './checklist-editor.vue';
import { configHint } from './config-labels';
import ExtensionsEditor from './extensions-editor.vue';
import IpAllowlistEditor from './ip-allowlist-editor.vue';
import MarkdownSettingEditor from './markdown-setting-editor.vue';
import ObservabilityStatus from './observability-status.vue';
import { securityGroups } from './security-groups';
import { useConfigGroups } from './use-config-groups';

defineOptions({ name: 'SettingsPanel' });

const props = defineProps<{
  title?: string;
  sections?: { key: ConfigApi.Section; editCode: string; editable: boolean; label: string }[];
}>();
const selectedSection = ref<ConfigApi.Section>();
const section = computed(
  () => props.sections?.find((item) => item.key === selectedSection.value) ?? props.sections?.[0],
);
const canEdit = computed(() => section.value?.editable ?? !props.sections);

function changeSection(key: number | string) {
  const next = props.sections?.find((item) => item.key === key);
  if (!next || next.key === section.value?.key || loading.value || savingAll.value) return;
  confirmDiscardChanges(isDirty.value, () => {
    selectedSection.value = next.key;
    changesOpen.value = false;
    groups.value = [];
    settings.value = [];
    invalidIPLists.value = {};
    void loadData();
  });
}

function updateSettings(input: ConfigApi.SaveParams) {
  return section.value
    ? updateSecuritySettingsApi(section.value.key, input)
    : updateConfigSettingsApi(input);
}

// 颜色选择器不能为空；没有设置颜色时显示默认主色，保存时仍为空。
const DEFAULT_PICKER_COLOR = '#1677ff';

// 使用须知：显示在页头标题下，点保存时在确认框里再提醒一次。
const USAGE_NOTICE =
  'system.texts.systemConfigurationAffectsPlatformBehaviorConfirmEachSettingBeforeSaving';

/**
 * 各类配置控件的最大宽度，按内容通常的长度给，不再一律占满整行：
 * short 数字、开关（240px）；medium 下拉、时区、存储位置（400px）；long 单行文字、密钥、图片地址、颜色（560px）；
 * wide 多行文字、文件后缀、IP 白名单（760px）；full Markdown 正文、多选清单、图库图片（整行）。
 */
const CONTROL_WIDTHS: Record<ConfigApi.Kind, 'full' | 'long' | 'medium' | 'short' | 'wide'> = {
  boolean: 'short',
  color: 'long',
  extensions: 'wide',
  'gallery-image': 'full',
  image: 'long',
  'ip-allowlist': 'wide',
  'ip-blocklist': 'wide',
  markdown: 'full',
  'multi-select': 'full',
  number: 'short',
  secret: 'long',
  select: 'medium',
  'storage-config': 'medium',
  string: 'long',
  textarea: 'wide',
  timezone: 'medium',
};

const SOURCE_TAGS: Record<ConfigApi.Source, { color: string; text: string }> = {
  custom: { color: 'blue', text: 'system.texts.customized' },
  default: { color: 'default', text: 'system.texts.defaultValue' },
  platform: { color: 'green', text: 'system.texts.inheritedFromPlatform' },
};

const loading = ref(false);
const changesOpen = ref(false);
const savingAll = ref(false);
const settings = ref<ConfigApi.Setting[]>([]);
const groups = ref<ConfigApi.Group[]>([]);
const observability = ref<ConfigApi.ObservabilityStatus | null>(null);
// 服务端识别到的当前请求 IP，IP 白名单编辑时提示它在不在名单里。
const clientIp = ref('');
// IP 白名单里有填错的条目时不能保存；服务端返回的已保存值总是有效的，重新加载或放弃修改时清除。
// IP 白名单、黑名单编辑器里有填写错误的配置项（键），保存前提示先改正。
const invalidIPLists = ref<Record<string, boolean>>({});
const storageConfigs = ref<StorageConfigApi.Item[]>([]);
// 时区列表约 400 项，打开页面时算一次；已保存的时区不在列表里时由 withTimezone 补上。
const timezoneChoices = timezoneOptions();

// 存储配置类的配置项（租户备份存放位置）只能选启用的对象存储；空值是只存本地目录。
// 当前选中的配置即使已停用或不在列表里也列出来，避免下拉框只显示一个 ID。
function storageConfigOptions(current: string) {
  const options = storageConfigs.value
    .filter((item) => item.driver !== 'local' && (item.status === 1 || item.id === current))
    .map((item) => ({ label: withNote(item.name, item.driver), value: item.id }));
  if (current && !options.some((option) => option.value === current)) {
    options.push({ label: current, value: current });
  }
  return [{ label: $t('system.texts.backupStorageLocalDirectory'), value: '' }, ...options];
}

async function loadStorageConfigs() {
  if (!settings.value.some((item) => item.kind === 'storage-config')) return;
  try {
    const result = await getStorageConfigListApi();
    storageConfigs.value = result.items;
  } catch {
    // 没有查看存储配置的权限时只显示当前值，不影响页面其他配置。
    storageConfigs.value = [];
  }
}
const savedState = ref<Record<string, string>>({});
const formState = reactive<Record<string, string>>({});
const { activeGroup, activeGroupKey, configGroups, selectGroup } = useConfigGroups(
  groups,
  settings,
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
  invalidIPLists.value = {};
}

async function loadData() {
  loading.value = true;
  try {
    if (section.value) {
      const key = section.value.key;
      const data = await getSecuritySettingsApi(key);
      if (key !== section.value?.key) return;
      const grouped = securityGroups(key, data.items);
      settings.value = grouped.items;
      groups.value = grouped.groups;
      clientIp.value = data.clientIp ?? '';
    } else if (!props.sections) {
      const data = await getConfigSettingsApi();
      settings.value = data.items;
      groups.value = data.groups;
      observability.value = data.observability ?? null;
      await loadStorageConfigs();
    }
    savedState.value = Object.fromEntries(settings.value.map((item) => [item.key, item.value]));
    resetLocalChanges();
    if (!configGroups.value.some((group) => group.group === activeGroupKey.value)) {
      activeGroupKey.value = configGroups.value[0]?.group ?? '';
    }
  } finally {
    loading.value = false;
  }
}

async function saveChanges() {
  savingAll.value = true;
  try {
    await updateSettings({ reset: [], values: changedValues.value });
    message.success($t('system.texts.savedSuccessfully'));
    await loadData();
  } finally {
    savingAll.value = false;
  }
}

/** 保存前再提醒一次使用须知，确认后才提交。 */
function saveAllGroups() {
  const invalidKinds = new Set(
    settings.value.filter((item) => invalidIPLists.value[item.key]).map((item) => item.kind),
  );
  if (invalidKinds.size > 0) {
    message.error(
      $t(
        invalidKinds.has('ip-allowlist')
          ? 'system.texts.ipAllowlistHasErrors'
          : 'system.texts.ipBlocklistHasErrors',
      ),
    );
    return;
  }
  Modal.confirm({
    content: $t(USAGE_NOTICE),
    okText: $t('system.texts.save'),
    onOk: saveChanges,
    title: $t('system.texts.saveChangesConfirm'),
  });
}

function restoreSetting(item: ConfigApi.Setting) {
  Modal.confirm({
    content: $t(restoreConfirm(item)),
    title: item.name,
    async onOk() {
      savingAll.value = true;
      try {
        // 只恢复这一项；其他还没保存的修改在重新加载后放回表单。
        const pending = Object.fromEntries(
          Object.entries(changedValues.value).filter(([key]) => key !== item.key),
        );
        await updateSettings({ reset: [item.key], values: {} });
        message.success($t('system.texts.savedSuccessfully'));
        await loadData();
        Object.assign(formState, pending);
      } finally {
        savingAll.value = false;
      }
    },
  });
}

function confirmDiscardChanges(dirty: boolean, onOk: () => void) {
  if (!dirty) {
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
  confirmDiscardChanges(isDirty.value, () => {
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
  <BusinessDataView
    :description="$t(USAGE_NOTICE)"
    fill
    :title="props.title ?? $t('navigation.ConfigManagement')"
  >
    <div class="system-config-page">
      <div class="system-config-layout">
        <a-tabs
          v-if="sections && sections.length > 1"
          :active-key="section?.key"
          @change="changeSection"
        >
          <a-tab-pane
            v-for="entry in sections"
            :key="entry.key"
            :tab="entry.label"
            :disabled="savingAll || loading"
          />
        </a-tabs>
        <div class="system-config-panel">
          <nav v-if="!sections || configGroups.length > 1" class="system-config-tabs">
            <button
              v-for="group in configGroups"
              :key="group.group"
              :aria-current="activeGroup?.group === group.group ? 'true' : undefined"
              :class="{ 'is-active': activeGroup?.group === group.group }"
              class="system-config-tab"
              type="button"
              @click="selectGroup(group.group)"
            >
              {{ group.title }}
            </button>
          </nav>

          <div class="system-config-main">
            <div class="system-config-toolbar">
              <h2 class="system-config-group-title">{{ activeGroup?.title }}</h2>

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
                  v-if="canEdit"
                  v-access:code="section ? section.editCode : 'system:config:edit'"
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
                  :class="[
                    `system-config-item--${CONTROL_WIDTHS[item.kind] ?? 'long'}`,
                    { 'system-config-section-item': item.kind === 'markdown' },
                  ]"
                  :extra="configHint(item)"
                >
                  <template #label>
                    <!-- 标题渲染在没有 for 的 label 里，点标题文字或来源标签时浏览器会转为点击里面的恢复按钮；阻止 label 的这个默认行为，恢复按钮自己的点击不受影响。 -->
                    <span
                      class="system-config-label"
                      :class="{ 'system-config-label--section': item.kind === 'markdown' }"
                      @click.prevent
                    >
                      {{ item.name }}
                      <a-tag :color="sourceTag(item).color">{{ $t(sourceTag(item).text) }}</a-tag>
                      <a-button
                        v-if="canEdit && item.source === 'custom' && !item.locked"
                        v-access:code="section ? section.editCode : 'system:config:edit'"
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
                    :disabled="!canEdit || item.locked || item.limit === 'min'"
                    :un-checked-children="$t('system.texts.disabled')"
                    @change="(checked: boolean) => (formState[item.key] = String(checked))"
                  />
                  <a-input-number
                    v-else-if="item.kind === 'number'"
                    :disabled="!canEdit || item.locked"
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
                    :disabled="!canEdit || item.locked"
                    :options="item.options"
                    :value="formState[item.key]"
                    @change="(value: string) => (formState[item.key] = value)"
                  />
                  <a-select
                    v-else-if="item.kind === 'storage-config'"
                    :disabled="!canEdit || item.locked"
                    :options="storageConfigOptions(formState[item.key] ?? '')"
                    :value="formState[item.key] ?? ''"
                    @change="(value: string) => (formState[item.key] = value)"
                  />
                  <a-select
                    v-else-if="item.kind === 'timezone'"
                    :disabled="!canEdit || item.locked"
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
                    :disabled="!canEdit || item.locked"
                    :suggestions="item.defaultValue"
                  />
                  <ChecklistEditor
                    v-else-if="item.kind === 'multi-select'"
                    v-model:value="formState[item.key]"
                    :disabled="!canEdit || item.locked"
                    :options="item.options"
                  />
                  <IpAllowlistEditor
                    v-else-if="item.kind === 'ip-allowlist' || item.kind === 'ip-blocklist'"
                    v-model:value="formState[item.key]"
                    :client-ip="clientIp"
                    :disabled="!canEdit || item.locked"
                    :mode="item.kind === 'ip-blocklist' ? 'block' : 'allow'"
                    @update:invalid="
                      (invalid: boolean) =>
                        (invalidIPLists = { ...invalidIPLists, [item.key]: invalid })
                    "
                  />
                  <!-- 密文只显示是否设置；输入的新值保存后替换，留空不提交。 -->
                  <a-input-password
                    v-else-if="item.kind === 'secret'"
                    v-model:value="formState[item.key]"
                    autocomplete="new-password"
                    :disabled="!canEdit || item.locked"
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
                    :disabled="!canEdit || item.locked"
                    :rows="4"
                  />
                  <MarkdownSettingEditor
                    v-else-if="item.kind === 'markdown'"
                    v-model:value="formState[item.key]"
                    :disabled="!canEdit || item.locked"
                  />
                  <div v-else-if="item.kind === 'image'" class="system-config-inline">
                    <a-input
                      v-model:value="formState[item.key]"
                      :disabled="!canEdit || item.locked"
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
                    :disabled="!canEdit || item.locked"
                    :model-value="formState[item.key]"
                    @update:model-value="(value: string) => (formState[item.key] = value)"
                  />
                  <div v-else-if="item.kind === 'color'" class="system-config-inline">
                    <input
                      :aria-label="item.name"
                      :disabled="!canEdit || item.locked"
                      :value="formState[item.key] || DEFAULT_PICKER_COLOR"
                      class="system-config-color"
                      type="color"
                      @input="
                        (event) => (formState[item.key] = (event.target as HTMLInputElement).value)
                      "
                    />
                    <a-input
                      v-model:value="formState[item.key]"
                      :disabled="!canEdit || item.locked"
                      allow-clear
                      placeholder="#RRGGBB"
                    />
                  </div>
                  <a-input
                    v-else
                    v-model:value="formState[item.key]"
                    :disabled="!canEdit || item.locked"
                  />
                </a-form-item>
              </a-form>
            </a-spin>
          </div>
        </div>
      </div>
    </div>
    <ConfigChanges
      :key="section?.key"
      v-model:open="changesOpen"
      :section="section?.key"
      :settings="settings"
    />
  </BusinessDataView>
</template>

<style scoped>
/* 页面和卡片一起撑满内容区高度：分组内容短时卡片也到底，切换分组时底边不上下跳。 */
.system-config-page {
  display: flex;
  flex: 1;
  flex-direction: column;
  container-type: inline-size;
}

/*
 * 整页收成一列，在内容区居中，大屏上不必把视线移到最左边。最大宽 1200px：左栏分组 200px，
 * 右栏约 968px，放得下最宽 760px 的控件和协议的编辑、预览两栏。内容区比这窄时照旧占满。
 */
.system-config-layout {
  display: flex;
  flex: 1;
  flex-direction: column;
  width: 100%;
  max-width: 1200px;
  margin-inline: auto;
}

.system-config-panel {
  display: flex;
  flex: 1;
  overflow: hidden;
  color: hsl(var(--card-foreground));
  background: hsl(var(--card));
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
}

.system-config-tabs {
  display: flex;
  flex: none;
  flex-direction: column;
  gap: 2px;
  width: 200px;
  padding: 8px;
  border-inline-end: 1px solid hsl(var(--border));
}

.system-config-tab {
  min-height: 40px;
  padding: 8px 12px;
  line-height: 1.5;
  color: hsl(var(--muted-foreground));
  text-align: start;
  cursor: pointer;
  background: transparent;
  border: 0;
  border-radius: 6px;
}

.system-config-tab:hover {
  color: hsl(var(--foreground));
  background: hsl(var(--accent));
}

.system-config-tab.is-active {
  font-weight: 500;
  color: hsl(var(--primary));
  background: hsl(var(--primary) / 15%);
}

.system-config-main {
  flex: 1;
  min-width: 0;
}

.system-config-toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 12px;
  align-items: center;
  justify-content: space-between;
  min-height: 48px;
  padding: 8px 16px;
  border-bottom: 1px solid hsl(var(--border));
}

.system-config-group-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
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

/* 卡片窄于 800px（左栏 200 + 单行文字控件 560 + 内边距 32 ≈ 792）时右栏放不下常用控件，分组回到顶部横排。 */
@container (width < 800px) {
  .system-config-panel {
    flex-direction: column;
  }

  .system-config-tabs {
    flex-direction: row;
    gap: 0;
    width: auto;
    padding: 0 8px;
    overflow-x: auto;
    border-inline-end: 0;
    border-bottom: 1px solid hsl(var(--border));
  }

  .system-config-tab {
    flex: none;
    height: 48px;
    white-space: nowrap;
    border-bottom: 2px solid transparent;
    border-radius: 0;
  }

  .system-config-tab:hover,
  .system-config-tab.is-active {
    background: transparent;
  }

  .system-config-tab.is-active {
    border-bottom-color: hsl(var(--primary));
  }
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

/* 控件按配置类型限制最大宽度（见 CONTROL_WIDTHS）；下拉和数字框在这个宽度内占满。 */
.system-config-form :deep(.system-config-item--short .ant-form-item-control-input) {
  max-width: 240px;
}

.system-config-form :deep(.system-config-item--medium .ant-form-item-control-input) {
  max-width: 400px;
}

.system-config-form :deep(.system-config-item--long .ant-form-item-control-input) {
  max-width: 560px;
}

.system-config-form :deep(.system-config-item--wide .ant-form-item-control-input) {
  max-width: 760px;
}

/* 说明文字不随整行拉得太长，便于阅读。 */
.system-config-form :deep(.ant-form-item-extra) {
  max-width: 760px;
}
</style>
