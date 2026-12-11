<script lang="ts" setup>
import type { AllowlistEntry, AllowlistEntryError } from './ip-allowlist';

import { computed, ref, watch } from 'vue';

import { $t } from '#/locales';

import {
  allowlistIncludes,
  entryErrors,
  MAX_ALLOWLIST_ENTRIES,
  MAX_ALLOWLIST_NOTE_LENGTH,
  parseAllowlist,
  serializeAllowlist,
} from './ip-allowlist';

interface Props {
  /** 服务端识别到的当前请求 IP；白名单保存时必须包含它，黑名单保存时不能包含它。 */
  clientIp: string;
  disabled?: boolean;
  /** allow：后台登录 IP 白名单；block：全局 IP 黑名单。 */
  mode?: 'allow' | 'block';
  value?: string;
}

interface Row extends AllowlistEntry {
  id: number;
}

/**
 * IP 名单逐条录入（后台登录 IP 白名单、全局 IP 黑名单）：每条一个 IP 或网段，可写备注；随时显示当前 IP 在不在名单里，
 * 填错的那一条直接标出原因。配置值仍是一行一条的文本（「IP 或网段 # 备注」）。
 */
const props = withDefaults(defineProps<Props>(), { disabled: false, mode: 'allow', value: '' });
const emit = defineEmits<{
  'update:invalid': [invalid: boolean];
  'update:value': [value: string];
}>();

let nextId = 0;
const rows = ref<Row[]>([]);
// 最近一次由这里发出的值：外部的值与它不同（重新加载、恢复默认）时才按外部的值重建，避免刚添加的空行被冲掉。
let emittedValue: string | undefined;

function toRows(text: string): Row[] {
  return parseAllowlist(text).map((entry) => ({ ...entry, id: (nextId += 1) }));
}

watch(
  () => props.value ?? '',
  (value) => {
    if (value !== emittedValue) rows.value = toRows(value);
  },
  { immediate: true },
);

const errors = computed(() => entryErrors(rows.value));
const filledCount = computed(
  () => rows.value.filter((row) => row.address.trim() || row.note.trim()).length,
);
const hasEntries = computed(() => rows.value.some((row) => row.address.trim()));
const currentIncluded = computed(() => allowlistIncludes(rows.value, props.clientIp));
const canAdd = computed(() => !props.disabled && rows.value.length < MAX_ALLOWLIST_ENTRIES);

watch(errors, (list) => emit('update:invalid', list.some(Boolean)), { immediate: true });

const isBlocklist = computed(() => props.mode === 'block');

/** 黑名单：名单为空不拦截；当前 IP 在名单里时保存会被拒绝，提示删掉它。 */
const blocklistStatus = computed(() => {
  if (!hasEntries.value) {
    return { text: $t('system.texts.ipBlocklistEmpty'), type: 'info' as const };
  }
  if (!props.clientIp) {
    return { text: $t('system.texts.ipBlocklistCurrentUnknown'), type: 'info' as const };
  }
  return currentIncluded.value
    ? {
        text: $t('system.texts.ipBlocklistCurrentIncluded', { ip: props.clientIp }),
        type: 'error' as const,
      }
    : {
        text: $t('system.texts.ipBlocklistCurrentOutside', { ip: props.clientIp }),
        type: 'success' as const,
      };
});

const status = computed(() => {
  if (isBlocklist.value) return blocklistStatus.value;
  if (!hasEntries.value) {
    return {
      text: props.clientIp
        ? $t('system.texts.ipAllowlistEmpty', { ip: props.clientIp })
        : $t('system.texts.ipAllowlistEmptyUnknownIp'),
      type: 'info' as const,
    };
  }
  if (!props.clientIp) {
    return { text: $t('system.texts.ipAllowlistCurrentUnknown'), type: 'warning' as const };
  }
  return currentIncluded.value
    ? {
        text: $t('system.texts.ipAllowlistCurrentIncluded', { ip: props.clientIp }),
        type: 'success' as const,
      }
    : {
        text: $t('system.texts.ipAllowlistCurrentMissing', { ip: props.clientIp }),
        type: 'warning' as const,
      };
});

function errorText(error: AllowlistEntryError): string {
  switch (error.code) {
    case 'duplicate': {
      return $t('system.texts.ipAllowlistDuplicate', { line: error.line });
    }
    case 'invalidAddress': {
      return $t('system.texts.ipAllowlistInvalidAddress');
    }
    case 'missingAddress': {
      return $t('system.texts.ipAllowlistMissingAddress');
    }
    case 'noteTooLong': {
      return $t('system.texts.ipAllowlistNoteTooLong', { max: MAX_ALLOWLIST_NOTE_LENGTH });
    }
  }
}

function emitValue() {
  emittedValue = serializeAllowlist(rows.value);
  emit('update:value', emittedValue);
}

function updateRow(id: number, patch: Partial<AllowlistEntry>) {
  rows.value = rows.value.map((row) => (row.id === id ? { ...row, ...patch } : row));
  emitValue();
}

function addRow(address = '') {
  if (!canAdd.value) return;
  rows.value = [...rows.value, { address, id: (nextId += 1), note: '' }];
  emitValue();
}

function removeRow(id: number) {
  rows.value = rows.value.filter((row) => row.id !== id);
  emitValue();
}
</script>

<template>
  <div class="ip-allowlist">
    <a-alert
      class="ip-allowlist-status"
      data-test="ip-allowlist-status"
      :message="status.text"
      show-icon
      :type="status.type"
    />
    <div
      v-for="(row, index) in rows"
      :key="row.id"
      class="ip-allowlist-row"
      data-test="ip-allowlist-row"
    >
      <span class="ip-allowlist-index">{{ index + 1 }}</span>
      <div class="ip-allowlist-fields">
        <div class="ip-allowlist-inputs">
          <!-- # 用来分隔备注，地址里不能出现。 -->
          <a-input
            class="ip-allowlist-address"
            data-test="ip-allowlist-address"
            :disabled="props.disabled"
            :placeholder="$t('system.texts.ipAllowlistAddressPlaceholder')"
            :status="errors[index] && errors[index]!.code !== 'noteTooLong' ? 'error' : undefined"
            :value="row.address"
            @update:value="
              (value: string) => updateRow(row.id, { address: value.replaceAll('#', '') })
            "
          />
          <a-input
            class="ip-allowlist-note"
            data-test="ip-allowlist-note"
            :disabled="props.disabled"
            :maxlength="MAX_ALLOWLIST_NOTE_LENGTH"
            :placeholder="$t('system.texts.ipAllowlistNotePlaceholder')"
            :status="errors[index]?.code === 'noteTooLong' ? 'error' : undefined"
            :value="row.note"
            @update:value="(value: string) => updateRow(row.id, { note: value })"
          />
          <a-button
            danger
            data-test="ip-allowlist-remove"
            :disabled="props.disabled"
            type="link"
            @click="removeRow(row.id)"
          >
            {{ $t('system.texts.ipAllowlistRemove') }}
          </a-button>
        </div>
        <p v-if="errors[index]" class="ip-allowlist-error" data-test="ip-allowlist-error">
          {{ errorText(errors[index]!) }}
        </p>
      </div>
    </div>
    <div class="ip-allowlist-actions">
      <a-button data-test="ip-allowlist-add" :disabled="!canAdd" @click="addRow()">
        {{ $t('system.texts.ipAllowlistAdd') }}
      </a-button>
      <a-button
        v-if="!isBlocklist && props.clientIp && !currentIncluded"
        data-test="ip-allowlist-add-current"
        :disabled="!canAdd"
        @click="addRow(props.clientIp)"
      >
        {{ $t('system.texts.ipAllowlistAddCurrent', { ip: props.clientIp }) }}
      </a-button>
      <span class="ip-allowlist-count">
        {{
          $t('system.texts.ipAllowlistCount', { count: filledCount, max: MAX_ALLOWLIST_ENTRIES })
        }}
      </span>
    </div>
  </div>
</template>

<style scoped>
.ip-allowlist {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.ip-allowlist-status {
  margin-bottom: 4px;
}

.ip-allowlist-row {
  display: flex;
  gap: 8px;
  align-items: flex-start;
}

.ip-allowlist-index {
  flex: none;
  width: 24px;
  line-height: 32px;
  color: hsl(var(--muted-foreground));
  text-align: end;
}

.ip-allowlist-fields {
  flex: 1;
  min-width: 0;
}

.ip-allowlist-inputs {
  display: flex;
  gap: 8px;
  align-items: center;
}

.ip-allowlist-address {
  flex: 0 1 320px;
  font-family: var(--font-mono, ui-monospace, monospace);
}

.ip-allowlist-note {
  flex: 1 1 240px;
}

.ip-allowlist-error {
  margin: 4px 0 0;
  font-size: 12px;
  color: hsl(var(--destructive));
}

.ip-allowlist-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
  padding-inline-start: 32px;
}

.ip-allowlist-count {
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}
</style>
