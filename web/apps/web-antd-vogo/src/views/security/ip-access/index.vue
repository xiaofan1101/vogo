<script lang="ts" setup>
import { $t } from '#/locales';

import PolicyPanel from '../policy-panel.vue';

defineOptions({ name: 'IpAccess' });
</script>

<template>
  <PolicyPanel :areas="['ip-allowlist', 'ip-blocklist']" :title="$t('navigation.IpAccess')" />
</template>
