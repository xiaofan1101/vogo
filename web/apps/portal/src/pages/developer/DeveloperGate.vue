<script lang="ts" setup>
import type { DeveloperProfile } from '../../api';

import { computed } from 'vue';

import { copy, developerCopy as d } from '../../copy';

defineOptions({ name: 'PortalDeveloperGate' });

/** 开发者中心需要登录的页面的门槛：没登录、开发者中心没开放、还不是开发者、资格被停用时显示原因。 */
const props = defineProps<{
  error: string;
  loading: boolean;
  profile?: DeveloperProfile;
  requireDeveloper?: boolean;
  signedIn: boolean;
}>();

const blocked = computed(() => {
  if (!props.signedIn) return 'signIn';
  if (props.error) return 'error';
  if (!props.profile) return 'loading';
  if (!props.requireDeveloper) return '';
  if (!props.profile.exists) return 'profile';
  return props.profile.status === 1 ? '' : 'suspended';
});
</script>

<template>
  <div v-if="blocked === 'signIn'" class="developer-gate">
    <p>{{ d.signInFirst }}</p>
    <RouterLink class="primary-btn" to="/member">{{ copy.memberLogin }}</RouterLink>
  </div>
  <p v-else-if="blocked === 'error'" class="empty-state" role="alert">{{ error }}</p>
  <p v-else-if="blocked === 'loading'" class="empty-state" :aria-busy="loading">
    {{ copy.process }}
  </p>
  <div v-else-if="blocked === 'profile'" class="developer-gate">
    <p>{{ d.profileFirst }}</p>
    <RouterLink class="primary-btn" to="/developers/profile">{{ d.becomeDeveloper }}</RouterLink>
  </div>
  <p v-else-if="blocked === 'suspended'" class="empty-state" role="alert">{{ d.suspended }}</p>
  <slot v-else></slot>
</template>
