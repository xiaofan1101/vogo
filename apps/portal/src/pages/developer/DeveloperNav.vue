<script lang="ts" setup>
import { developerCopy as d } from '../../copy';

defineOptions({ name: 'PortalDeveloperNav' });
</script>

<template>
  <nav class="developer-nav" :aria-label="d.title">
    <RouterLink to="/developers" exact-active-class="active">{{ d.docs }}</RouterLink>
    <RouterLink to="/developers/apps" active-class="active">{{ d.myApps }}</RouterLink>
    <RouterLink to="/developers/profile" active-class="active">{{ d.profile }}</RouterLink>
  </nav>
</template>
