<script setup lang="ts">
import { RouterLink } from 'vue-router';

import { useAccess } from '@vben/access';

import { $t } from '#/locales';

defineOptions({ name: 'EmployeeAccount' });
defineProps<{ userId: string }>();
const emit = defineEmits<{ navigate: [] }>();
const { hasAccessByCodes } = useAccess();
</script>

<template>
  <a-space>
    <span>{{
      $t(userId === '0' ? 'identity.employees.notOpened' : 'identity.employees.opened')
    }}</span>
    <RouterLink
      v-if="userId !== '0' && hasAccessByCodes(['system:user:list'])"
      class="text-primary"
      :to="{ name: 'UserManagement', query: { userId, pageKey: '/system/user' } }"
      @click="emit('navigate')"
    >
      {{ $t('identity.employees.viewAccount') }}
    </RouterLink>
  </a-space>
</template>
