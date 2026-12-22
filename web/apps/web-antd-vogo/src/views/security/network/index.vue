<script lang="ts" setup>
import { $t } from '#/locales';

import PolicyPanel from '../policy-panel.vue';

defineOptions({ name: 'NetworkSecurity' });
</script>

<template>
  <PolicyPanel :areas="['network']" :title="$t('navigation.NetworkSecurity')" />
</template>
