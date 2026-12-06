<script lang="ts" setup>
import { useRouter } from 'vue-router';

import { $t } from '#/locales';
import { ENCRYPTION_CONFIG_LOCATION } from '#/views/system/config/encryption/options';

import { useEncryptionNotice } from './encryption-notice';

defineOptions({ name: 'EncryptionNotice' });

const router = useRouter();
const { visible } = useEncryptionNotice();
</script>

<template>
  <div v-if="visible" class="mr-2 flex items-center" data-test="encryption-notice">
    <a-alert banner class="!py-1" show-icon type="warning">
      <template #message>
        <span class="hidden whitespace-nowrap md:inline">
          {{ $t('system.encryption.notConfiguredNotice') }}
        </span>
        <a-button
          class="!h-auto !px-1 !py-0"
          data-test="encryption-notice-link"
          size="small"
          type="link"
          @click="router.push(ENCRYPTION_CONFIG_LOCATION)"
        >
          {{ $t('system.encryption.goConfigure') }}
        </a-button>
      </template>
    </a-alert>
  </div>
</template>
