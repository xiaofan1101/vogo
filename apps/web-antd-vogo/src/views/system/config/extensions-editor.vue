<script lang="ts" setup>
import { computed, ref } from 'vue';

import { message } from 'ant-design-vue';

import { $t } from '#/locales';
import { joinList } from '#/utils/list-text';

import { normalizeExtensions, splitExtensions } from './extensions';

interface Props {
  /** 平台限制了租户只能从这些后缀里选时传入（逗号分隔）；不传表示可以自由填写。 */
  allowed?: string;
  disabled?: boolean;
  /** 下拉里给出的常用后缀（配置的默认值），可以直接点选。 */
  suggestions?: string;
  value?: string;
}

/**
 * 允许文件后缀按标签录入：输入后按回车，或输入逗号、空格，前面的内容就成为标签，可以一次粘贴多个；
 * 没按回车就离开输入框时也会加上。自动转成小写并补上点，重复的合并，无效的提示后丢弃。
 * 平台限制了范围时只能加平台允许的后缀。
 * 输入由这里处理而不用 antd 的 tags 模式：tags 模式边打字边输入的逗号不会拆开，回车还会切换下拉里高亮的那一项，
 * 容易误删已有的后缀。
 */
const props = defineProps<Props>();
const emit = defineEmits<{ 'update:value': [value: string] }>();

// 也接受中文输入法的逗号（U+FF0C）和顿号（U+3001）。
const SEPARATORS = /[\s,\uFF0C\u3001]+/;

const search = ref('');
const selected = computed(() => splitExtensions(props.value ?? ''));
const allowedList = computed(() =>
  props.allowed === undefined ? undefined : splitExtensions(props.allowed),
);
const options = computed(() => {
  const list = allowedList.value ?? [
    ...new Set([...splitExtensions(props.suggestions ?? ''), ...selected.value]),
  ];
  return list.map((extension) => ({ label: extension, value: extension }));
});

/** 保存选中的后缀；平台限制了范围时，范围外的后缀提示后丢弃。 */
function save(values: string[]) {
  const allowed = allowedList.value;
  const outside = allowed ? values.filter((extension) => !allowed.includes(extension)) : [];
  if (outside.length > 0) {
    message.warning($t('system.texts.extensionsOutsidePlatform', { list: joinList(outside) }));
  }
  emit('update:value', values.filter((extension) => !outside.includes(extension)).join(','));
}

/** 把输入的文字加成标签：可以是用分隔符隔开的多个后缀。 */
function addTyped(text: string) {
  const { invalid, valid } = normalizeExtensions(text.split(SEPARATORS));
  if (invalid.length > 0) {
    message.warning($t('system.texts.extensionsIgnored', { list: joinList(invalid) }));
  }
  const added = valid.filter((extension) => !selected.value.includes(extension));
  if (added.length > 0) save([...selected.value, ...added]);
}

function onSearch(text: string) {
  const parts = text.split(SEPARATORS);
  if (parts.length === 1) {
    search.value = text;
    return;
  }
  search.value = parts.pop() ?? '';
  addTyped(parts.join(','));
}

// 在捕获阶段先处理回车：输入框里有文字时加成标签，不交给下拉框去切换高亮的选项。
function onKeydown(event: KeyboardEvent) {
  if (event.key !== 'Enter' || !search.value.trim()) return;
  event.preventDefault();
  event.stopPropagation();
  addTyped(search.value);
  search.value = '';
}

function onBlur() {
  if (!search.value.trim()) return;
  addTyped(search.value);
  search.value = '';
}

function onChange(values: string[]) {
  search.value = '';
  save(normalizeExtensions(values).valid);
}
</script>

<template>
  <div class="config-extensions" @keydown.capture="onKeydown">
    <a-select
      :default-active-first-option="false"
      :disabled="props.disabled"
      mode="multiple"
      :not-found-content="
        search.trim() && !allowedList ? $t('system.texts.extensionsPressEnter') : undefined
      "
      :options="options"
      :placeholder="
        $t(
          allowedList
            ? 'system.texts.extensionsPickPlaceholder'
            : 'system.texts.extensionsPlaceholder',
        )
      "
      :search-value="search"
      show-search
      :value="selected"
      @blur="onBlur"
      @change="(values: string[]) => onChange(values)"
      @search="onSearch"
    />
    <p v-if="selected.length === 0" class="config-extensions-empty" data-test="extensions-empty">
      {{
        $t(allowedList ? 'system.texts.extensionsRequired' : 'system.texts.extensionsUnrestricted')
      }}
    </p>
  </div>
</template>

<style scoped>
.config-extensions-empty {
  margin: 4px 0 0;
  font-size: 12px;
  color: hsl(var(--warning));
}
</style>
