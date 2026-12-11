<script setup lang="ts">
import type { ShortcutKeyAction, ShortcutKeyBindings } from '@vben/preferences';

import type {
  ShortcutKeyProblem,
  ShortcutKeyProblemDetail,
} from '../../../../shortcut-keys';

import { computed, onBeforeUnmount, ref } from 'vue';

import { RotateCw } from '@vben/icons';
import { $t } from '@vben/locales';
import { isMacOs } from '@vben/utils';

import { Switch } from '@vben-core/shadcn-ui';

import {
  comboFromEvent,
  findComboProblem,
  formatCombo,
  isModifierPress,
} from '../../../../shortcut-keys';

defineOptions({
  name: 'PreferenceShortcutKeyItem',
});

const props = withDefaults(
  defineProps<{
    action: ShortcutKeyAction;
    /** 各快捷键的名称，组合重复时提示和哪一个重复 */
    actionLabels: Record<ShortcutKeyAction, string>;
    /** 各快捷键当前生效的组合 */
    bindings: ShortcutKeyBindings;
    defaultBinding: string;
    disabled?: boolean;
  }>(),
  { disabled: false },
);

const enabled = defineModel<boolean>('enabled');
const binding = defineModel<string>('binding', { required: true });

const PROBLEM_MESSAGE_KEYS: Record<
  Exclude<ShortcutKeyProblem, 'conflict'>,
  string
> = {
  needsModifier: 'preferences.shortcutKeys.needsModifier',
  reserved: 'preferences.shortcutKeys.reserved',
  unsupported: 'preferences.shortcutKeys.unsupported',
};

const isMac = isMacOs();
const recording = ref(false);
const problem = ref<null | ShortcutKeyProblemDetail>(null);

const keyLabels = computed(() => formatCombo(binding.value, isMac));
const isCustomized = computed(() => binding.value !== props.defaultBinding);
const problemText = computed(() => {
  const detail = problem.value;
  if (!detail) return '';
  if (detail.problem === 'conflict') {
    const name = detail.conflictWith
      ? props.actionLabels[detail.conflictWith]
      : '';
    return $t('preferences.shortcutKeys.conflict', { name });
  }
  return $t(PROBLEM_MESSAGE_KEYS[detail.problem]);
});

function stopRecording() {
  recording.value = false;
  window.removeEventListener('keydown', handleRecordingKeydown, true);
}

function startRecording() {
  if (props.disabled || recording.value) return;
  problem.value = null;
  recording.value = true;
  // 捕获阶段监听：按键先到这里，页面上的快捷键和抽屉的 Esc 关闭都收不到。
  window.addEventListener('keydown', handleRecordingKeydown, true);
}

/** 组合可用时保存并返回 true，不可用时显示原因。 */
function applyCombo(combo: string): boolean {
  const detail = findComboProblem(combo, props.action, props.bindings, isMac);
  problem.value = detail;
  if (detail) return false;
  binding.value = combo;
  return true;
}

function handleRecordingKeydown(event: KeyboardEvent) {
  event.preventDefault();
  event.stopImmediatePropagation();
  if (event.code === 'Escape') {
    problem.value = null;
    stopRecording();
    return;
  }
  // 只按着修饰键时继续等主键。
  if (event.repeat || isModifierPress(event)) return;
  const combo = comboFromEvent(event, isMac);
  if (!combo) {
    problem.value = { problem: 'unsupported' };
    return;
  }
  if (applyCombo(combo)) stopRecording();
}

function handleBlur() {
  if (!recording.value) return;
  problem.value = null;
  stopRecording();
}

function handleReset() {
  stopRecording();
  applyCombo(props.defaultBinding);
}

onBeforeUnmount(stopRecording);
</script>

<template>
  <div
    :class="{ 'opacity-50': disabled }"
    class="my-1 w-full rounded-md px-2 py-2.5 hover:bg-accent"
  >
    <div class="flex w-full items-center">
      <span class="text-sm">
        <slot></slot>
      </span>
      <div class="ms-auto me-2 flex items-center gap-1">
        <button
          v-if="isCustomized && !disabled"
          :aria-label="$t('preferences.shortcutKeys.reset')"
          :title="$t('preferences.shortcutKeys.reset')"
          class="flex size-6 items-center justify-center rounded-md text-muted-foreground hover:bg-background hover:text-foreground"
          data-testid="shortcut-key-reset"
          type="button"
          @click="handleReset"
        >
          <RotateCw class="size-3" />
        </button>
        <button
          :aria-label="$t('preferences.shortcutKeys.recordTip')"
          :class="
            recording
              ? 'border-primary text-primary'
              : 'border-border text-muted-foreground hover:text-foreground'
          "
          :disabled="disabled"
          :title="$t('preferences.shortcutKeys.recordTip')"
          class="flex h-6 min-w-12 items-center justify-center rounded-md border bg-background px-1.5 text-xs disabled:cursor-not-allowed"
          data-testid="shortcut-key-record"
          type="button"
          @blur="handleBlur"
          @click="startRecording"
        >
          <template v-if="recording">
            {{ $t('preferences.shortcutKeys.recording') }}
          </template>
          <span v-else class="flex items-center gap-1" dir="ltr">
            <kbd v-for="(label, index) in keyLabels" :key="index">
              {{ label }}
            </kbd>
          </span>
        </button>
      </div>
      <Switch v-model="enabled" :disabled="disabled" />
    </div>
    <p v-if="problemText" class="mt-1 text-xs text-destructive" role="alert">
      {{ problemText }}
    </p>
  </div>
</template>
