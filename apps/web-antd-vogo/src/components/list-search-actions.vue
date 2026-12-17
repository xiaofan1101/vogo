<script lang="ts" setup>
import { $t } from '#/locales';

import ListRefreshButton from './list-refresh-button.vue';

defineOptions({ name: 'ListSearchActions' });
defineProps<{ disabled?: boolean; loading: boolean }>();
defineEmits<{ refresh: []; reset: [] }>();
</script>

<template>
  <div class="flex flex-wrap items-center gap-2">
    <a-button html-type="submit" type="primary" :disabled="disabled || loading">
      {{ $t('common.search') }}
    </a-button>
    <a-button :disabled="disabled || loading" @click="$emit('reset')">{{
      $t('common.reset')
    }}</a-button>
    <ListRefreshButton :loading="loading" :disabled="disabled" @click="$emit('refresh')" />
  </div>
</template>
