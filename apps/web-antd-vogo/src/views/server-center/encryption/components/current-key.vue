<script lang="ts" setup>
import type { EncryptionApi } from '#/api/server-center/encryption';

import { formatTime, providerLabel, t } from '../options';

defineOptions({ name: 'EncryptionCurrentKey' });

defineProps<{ status: EncryptionApi.Status }>();
</script>

<template>
  <a-descriptions bordered :column="{ xs: 1, md: 2 }" data-test="encryption-current" size="small">
    <a-descriptions-item :label="t('configured')">
      <a-tag :color="status.configured ? 'success' : 'error'" data-test="encryption-configured">
        {{ status.configured ? t('configuredYes') : t('configuredNo') }}
      </a-tag>
    </a-descriptions-item>
    <template v-if="status.current">
      <a-descriptions-item :label="t('mode')">
        {{ t(`modes.${status.current.mode}`) }}
      </a-descriptions-item>
      <template v-if="status.current.mode === 'kms'">
        <a-descriptions-item :label="t('provider')">
          {{ providerLabel(status.current.provider) }}
        </a-descriptions-item>
        <a-descriptions-item
          v-if="status.current.region"
          :label="t(status.current.provider === 'azure' ? 'vaultUrl' : 'region')"
        >
          <span class="break-all">{{ status.current.region }}</span>
        </a-descriptions-item>
        <a-descriptions-item :label="t('keyId')">
          <span class="break-all font-mono">{{ status.current.keyId }}</span>
        </a-descriptions-item>
        <a-descriptions-item v-if="status.current.keyVersion" :label="t('keyVersion')">
          <span class="break-all font-mono">{{ status.current.keyVersion }}</span>
        </a-descriptions-item>
        <a-descriptions-item v-if="status.current.endpoint" :label="t('endpoint')">
          <span class="break-all">{{ status.current.endpoint }}</span>
        </a-descriptions-item>
      </template>
      <a-descriptions-item v-else :label="t('fingerprint')">
        <span class="font-mono" data-test="encryption-current-fingerprint">
          {{ status.current.fingerprint }}
        </span>
      </a-descriptions-item>
      <a-descriptions-item :label="t('addedAt')">
        {{ formatTime(status.current.addedAt) }}
      </a-descriptions-item>
    </template>
  </a-descriptions>
</template>
