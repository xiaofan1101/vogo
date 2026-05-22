<script lang="ts" setup>
import { reactive, ref } from "vue";

import { message } from "ant-design-vue";

import { testStrategyApi } from "#/api/strategy/strategy";

defineOptions({ name: "StrategyTestRunner" });

const loading = ref(false);
const result = ref<null | { error: string; matched: boolean }>(null);
const formState = reactive({
  actionsJson:
    '[{"actionType":"security.alert","actionParams":{"level":"high"},"sort":0,"status":1}]',
  conditionExpression: 'riskScore >= 80 && path.startsWith("/api/v1/admin")',
  contextJson:
    '{"tenantId":"default","riskScore":90,"path":"/api/v1/admin/member/list","sourceIp":"127.0.0.1"}',
});

async function handleRun() {
  loading.value = true;
  try {
    const context = JSON.parse(formState.contextJson || "{}") as Record<string, any>;
    const actions = JSON.parse(formState.actionsJson || "[]");
    result.value = await testStrategyApi({
      actions,
      conditionExpression: formState.conditionExpression,
      context,
    });
    if (result.value.error) message.error(result.value.error);
  } catch {
    message.error("上下文或动作 JSON 格式不正确");
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <div class="p-4">
    <a-card title="策略测试运行">
      <a-form :label-col="{ span: 3 }">
        <a-form-item label="CEL 条件">
          <a-textarea
            v-model:value="formState.conditionExpression"
            :auto-size="{ minRows: 3, maxRows: 6 }"
          />
        </a-form-item>
        <a-form-item label="上下文">
          <a-textarea
            v-model:value="formState.contextJson"
            :auto-size="{ minRows: 5, maxRows: 10 }"
          />
        </a-form-item>
        <a-form-item label="动作">
          <a-textarea
            v-model:value="formState.actionsJson"
            :auto-size="{ minRows: 4, maxRows: 8 }"
          />
        </a-form-item>
        <a-form-item>
          <a-button :loading="loading" type="primary" @click="handleRun">运行测试</a-button>
        </a-form-item>
      </a-form>
      <a-alert
        v-if="result"
        :message="result.matched ? '策略命中' : '策略未命中'"
        :type="result.error ? 'error' : result.matched ? 'success' : 'info'"
        show-icon
      />
    </a-card>
  </div>
</template>
