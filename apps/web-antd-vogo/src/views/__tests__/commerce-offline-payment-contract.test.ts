import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

const appRoot = join(process.cwd(), 'apps/web-antd-vogo');
const source = (path: string) => readFileSync(join(appRoot, path), 'utf8');

describe('commerce offline payment contract', () => {
  it('requires a receipt voucher before confirming a payment', () => {
    const api = source('src/api/platform/commerce.ts');
    const page = source('src/views/tenant/commerce/index.vue');
    const payModal = page.slice(
      page.indexOf('v-model:open="payOpen"'),
      page.indexOf('v-model:open="invoiceOpen"'),
    );

    expect(api).toContain('voucherNo: string');
    expect(api).toContain('confirmedByName: string');
    expect(page).toContain('const voucherNo = payForm.voucherNo.trim()');
    expect(page).toContain("message.warning($t('tenant.commerce.validateVoucherNo'))");
    expect(payModal).toContain('v-model:value="payForm.voucherNo"');
    expect(payModal).toContain(':maxlength="128"');
    expect(payModal).toContain(':maxlength="500"');
    expect(payModal).toContain(':confirm-loading="paying"');
  });

  // 渠道类型名由后端按界面语言翻译后返回，前端不再按渠道编码维护名称对照。
  it('shows the channel type names translated by the server', () => {
    const api = source('src/api/platform/commerce.ts');
    const page = source('src/views/tenant/commerce/index.vue');
    const zhLocale = JSON.parse(source('src/locales/langs/zh-CN/tenant.json'));

    expect(api).toContain('providerTypeName: string');
    expect(api).toContain('typeName: string');
    expect(page).toContain('{{ record.providerTypeName }}');
    expect(page).not.toContain('mockpay');
    expect(zhLocale.commerce.providerNames).toBeUndefined();
  });
});
