<script lang="ts" setup>
import { useRouter } from 'vue-router';

import { $t } from '#/locales';
import { ENCRYPTION_PAGE_PATH } from '#/views/server-center/encryption/options';

import { useEncryptionNotice } from './encryption-notice';

defineOptions({ name: 'EncryptionNotice' });

const router = useRouter();
const { visible } = useEncryptionNotice();
</script>

<template>
  <!--
    顶栏右侧按钮很多，1280 以下的屏幕放不下整句提示，会把用户头像挤出屏幕：
    窄屏只留图标和「去配置」，悬停看全文；宽屏显示提示，过长的译文省略。
  -->
  <div
    v-if="visible"
    :title="$t('server-center.encryption.notConfiguredNotice')"
    class="me-2 flex items-center"
    data-test="encryption-notice"
  >
    <a-alert banner class="!py-1" show-icon type="warning">
      <template #message>
        <span class="hidden max-w-80 truncate align-bottom xl:inline-block">
          {{ $t('server-center.encryption.notConfiguredNotice') }}
        </span>
        <a-button
          class="!h-auto !px-1 !py-0"
          data-test="encryption-notice-link"
          size="small"
          type="link"
          @click="router.push(ENCRYPTION_PAGE_PATH)"
        >
          {{ $t('server-center.encryption.goConfigure') }}
        </a-button>
      </template>
    </a-alert>
  </div>
</template>
