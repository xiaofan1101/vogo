<script lang="ts" setup>
import { $t } from '#/locales';

import PolicyPanel from '../policy-panel.vue';

defineOptions({ name: 'LoginPolicy' });
</script>

<template>
  <PolicyPanel :areas="['login-policy']" :title="$t('navigation.LoginPolicy')" />
</template>
