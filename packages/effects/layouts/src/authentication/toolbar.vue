<script setup lang="ts">
import type { ToolbarType } from './types';

import { computed } from 'vue';

import { $t } from '@vben/locales';
import { preferences } from '@vben/preferences';

import { VbenTooltip } from '@vben-core/shadcn-ui';

import {
  AuthenticationColorToggle,
  AuthenticationLayoutToggle,
  LanguageToggle,
  ThemeToggle,
} from '../widgets';

interface Props {
  toolbarList?: ToolbarType[];
}

defineOptions({
  name: 'AuthenticationToolbar',
});

const props = withDefaults(defineProps<Props>(), {
  toolbarList: () => ['color', 'language', 'layout', 'theme'],
});

const showColor = computed(() => props.toolbarList.includes('color'));
const showLayout = computed(() => props.toolbarList.includes('layout'));
const showLanguage = computed(() => props.toolbarList.includes('language'));
const showTheme = computed(() => props.toolbarList.includes('theme'));
</script>

<template>
  <div
    :class="{
      'rounded-3xl bg-accent px-3 py-1': toolbarList.length > 1,
    }"
    class="absolute top-4 right-2 z-10 flex-center"
  >
    <!-- Only show on medium and larger screens -->
    <div class="hidden md:flex">
      <AuthenticationColorToggle v-if="showColor" />
      <VbenTooltip v-if="showLayout" side="bottom">
        <template #trigger>
          <!-- 布局切换的根节点是下拉菜单，本身不渲染元素，需要一层元素给提示定位。 -->
          <div>
            <AuthenticationLayoutToggle />
          </div>
        </template>
        {{ $t('authentication.toolbar.layout') }}
      </VbenTooltip>
    </div>
    <!-- Always show Language and Theme toggles -->
    <VbenTooltip
      v-if="showLanguage && preferences.widget.languageToggle"
      side="bottom"
    >
      <template #trigger>
        <LanguageToggle />
      </template>
      {{ $t('preferences.widget.languageToggle') }}
    </VbenTooltip>
    <VbenTooltip
      v-if="showTheme && preferences.widget.themeToggle"
      side="bottom"
    >
      <template #trigger>
        <ThemeToggle />
      </template>
      {{ $t('preferences.theme.title') }}
    </VbenTooltip>
  </div>
</template>
