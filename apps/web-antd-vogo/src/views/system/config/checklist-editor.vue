<script lang="ts" setup>
import type { ConfigApi } from '#/api/system/config';

import { computed } from 'vue';

import { $t } from '#/locales';

interface Props {
  disabled?: boolean;
  /** 选项的取值和服务端翻译好的名称。 */
  options: ConfigApi.Option[];
  value?: string;
}

/**
 * 多选配置逐项勾选（如操作日志模块）：每项显示名称和取值，可以全选或全部取消。
 * 配置值是逗号分隔的取值，按选项列表的顺序保存，不认识的取值丢弃。
 */
const props = defineProps<Props>();
const emit = defineEmits<{ 'update:value': [value: string] }>();

const selected = computed(() => new Set((props.value ?? '').split(',').map((item) => item.trim())));
const values = computed(() => props.options.map((option) => option.value));
const selectedCount = computed(
  () => values.value.filter((option) => selected.value.has(option)).length,
);

function emitSelection(chosen: Set<string>) {
  emit('update:value', values.value.filter((option) => chosen.has(option)).join(','));
}

function toggle(option: string, checked: boolean) {
  const chosen = new Set(selected.value);
  if (checked) {
    chosen.add(option);
  } else {
    chosen.delete(option);
  }
  emitSelection(chosen);
}
</script>

<template>
  <div class="config-checklist">
    <div class="config-checklist-actions">
      <a-button
        data-test="checklist-all"
        :disabled="props.disabled"
        size="small"
        type="link"
        @click="emitSelection(new Set(values))"
      >
        {{ $t('system.texts.checklistAll') }}
      </a-button>
      <a-button
        data-test="checklist-none"
        :disabled="props.disabled"
        size="small"
        type="link"
        @click="emitSelection(new Set())"
      >
        {{ $t('system.texts.checklistNone') }}
      </a-button>
      <span class="config-checklist-count">
        {{
          $t('system.texts.checklistCount', { count: selectedCount, total: props.options.length })
        }}
      </span>
    </div>
    <div class="config-checklist-grid">
      <a-checkbox
        v-for="option in props.options"
        :key="option.value"
        :checked="selected.has(option.value)"
        :disabled="props.disabled"
        @change="
          (event: { target: { checked: boolean } }) => toggle(option.value, event.target.checked)
        "
      >
        <span>{{ option.label }}</span>
        <span class="config-checklist-code">{{ option.value }}</span>
      </a-checkbox>
    </div>
  </div>
</template>

<style scoped>
.config-checklist-actions {
  display: flex;
  gap: 4px;
  align-items: center;
  margin-bottom: 8px;
}

.config-checklist-count {
  margin-inline-start: 8px;
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}

.config-checklist-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 8px 16px;
}

/* antd 的复选框之间默认有左边距，网格里由 gap 统一留间距。 */
.config-checklist-grid :deep(.ant-checkbox-wrapper) {
  margin-inline-start: 0;
}

/*
 * antd 把方框放在整项的垂直中间：名称折成两行，或同一行里别的项折行把这一项撑高时，方框会往下掉、和文字错开。
 * 改成方框占一行文字的高度、在这一行里居中，始终和第一行文字对齐。
 */
.config-checklist-grid :deep(.ant-checkbox) {
  display: flex;
  align-items: center;
  align-self: flex-start;
  height: 1lh;
  line-height: inherit;
}

.config-checklist-code {
  margin-inline-start: 6px;
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}
</style>
