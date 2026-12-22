<script lang="ts" setup>
import type { SiteAction } from './section-schema';

import { $t } from '#/locales';

defineOptions({ name: 'CmsSiteActionFields' });

defineProps<{ label: string }>();

const action = defineModel<SiteAction>({ required: true });
</script>

<template>
  <a-form-item :label="label">
    <div class="flex gap-2">
      <a-input
        v-model:value="action.text"
        :maxlength="20"
        :placeholder="$t('cms.site.fields.actionText')"
      />
      <a-input
        v-model:value="action.url"
        :maxlength="512"
        :placeholder="$t('cms.site.fields.actionUrl')"
      />
    </div>
  </a-form-item>
</template>
