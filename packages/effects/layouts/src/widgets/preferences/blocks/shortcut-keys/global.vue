<script setup lang="ts">
import type { Ref } from 'vue';

import type { ShortcutKeyAction, ShortcutKeyBindings } from '@vben/preferences';

import { computed } from 'vue';

import { $t } from '@vben/locales';
import { preferencesManager } from '@vben/preferences';
import { isMacOs } from '@vben/utils';

import {
  resolveBindings,
  SHORTCUT_KEY_ACTIONS,
} from '../../../../shortcut-keys';
import SwitchItem from '../switch-item.vue';
import ShortcutKeyItem from './shortcut-key-item.vue';

defineOptions({
  name: 'PreferenceGeneralConfig',
});

const shortcutKeysEnable = defineModel<boolean>('shortcutKeysEnable');
const shortcutKeysGlobalSearch = defineModel<boolean>(
  'shortcutKeysGlobalSearch',
);
const shortcutKeysGlobalPreferences = defineModel<boolean>(
  'shortcutKeysGlobalPreferences',
);
const shortcutKeysLogout = defineModel<boolean>('shortcutKeysLogout');
const shortcutKeysLockScreen = defineModel<boolean>('shortcutKeysLockScreen');
const shortcutKeysEscape = defineModel<boolean>('shortcutKeysEscape');
const shortcutKeysBindings = defineModel<ShortcutKeyBindings>(
  'shortcutKeysBindings',
);

const enabledModels: Record<ShortcutKeyAction, Ref<boolean | undefined>> = {
  globalLockScreen: shortcutKeysLockScreen,
  globalLogout: shortcutKeysLogout,
  globalPreferences: shortcutKeysGlobalPreferences,
  globalSearch: shortcutKeysGlobalSearch,
};

const defaultBindings = computed(
  () => preferencesManager.getInitialPreferences().shortcutKeys.bindings,
);

/** 当前生效的组合：保存的组合无效时显示和使用默认组合。 */
const bindings = computed(() =>
  resolveBindings(shortcutKeysBindings.value, defaultBindings.value, isMacOs()),
);

const actionLabels = computed<Record<ShortcutKeyAction, string>>(() => ({
  globalLockScreen: $t('ui.widgets.lockScreen.title'),
  globalLogout: $t('preferences.shortcutKeys.logout'),
  globalPreferences: $t('preferences.shortcutKeys.preferences'),
  globalSearch: $t('preferences.shortcutKeys.search'),
}));

function updateBinding(action: ShortcutKeyAction, combo: string) {
  shortcutKeysBindings.value = { ...bindings.value, [action]: combo };
}

function updateEnabled(action: ShortcutKeyAction, value: boolean | undefined) {
  enabledModels[action].value = value === true;
}
</script>

<template>
  <SwitchItem v-model="shortcutKeysEnable">
    {{ $t('preferences.shortcutKeys.title') }}
  </SwitchItem>
  <ShortcutKeyItem
    v-for="action in SHORTCUT_KEY_ACTIONS"
    :key="action"
    :action="action"
    :action-labels="actionLabels"
    :binding="bindings[action]"
    :bindings="bindings"
    :default-binding="defaultBindings[action]"
    :disabled="!shortcutKeysEnable"
    :enabled="enabledModels[action].value"
    @update:binding="(combo: string) => updateBinding(action, combo)"
    @update:enabled="(value?: boolean) => updateEnabled(action, value)"
  >
    {{ actionLabels[action] }}
  </ShortcutKeyItem>
  <SwitchItem v-model="shortcutKeysEscape" :disabled="!shortcutKeysEnable">
    {{ $t('preferences.shortcutKeys.escape') }}
    <template #shortcut> Esc </template>
  </SwitchItem>
</template>
