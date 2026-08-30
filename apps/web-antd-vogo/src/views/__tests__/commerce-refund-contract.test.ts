import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

const appRoot = join(process.cwd(), 'apps/web-antd-vogo');
const source = (path: string) => readFileSync(join(appRoot, path), 'utf8');

describe('commerce refund recovery contract', () => {
  it('retries pending refunds from the refund table with the original request id', () => {
    const page = source('src/views/tenant/commerce/index.vue');
    const paymentsPane = page.slice(
      page.indexOf('<a-tab-pane key="payments"'),
      page.indexOf('<a-tab-pane key="refunds"'),
    );
    const refundsPane = page.slice(
      page.indexOf('<a-tab-pane key="refunds"'),
      page.indexOf('<a-tab-pane key="invoices"'),
    );

    expect(paymentsPane).not.toContain('retryRefund(record)');
    expect(refundsPane).toContain('retryRefund(record)');
    expect(page).toContain('refundForm.requestId = refund.id');
  });

  it('sends and translates the stable refund request id flow', () => {
    const api = source('src/api/platform/commerce.ts');
    const zhLocale = JSON.parse(source('src/locales/langs/zh-CN/tenant.json'));
    const enLocale = JSON.parse(source('src/locales/langs/en-US/tenant.json'));

    expect(api).toContain('requestId: string');
    expect(api).toContain('data: CommerceApi.RefundCreateParams');
    expect(zhLocale.commerce.retryRefund).toBeTruthy();
    expect(enLocale.commerce.retryRefund).toBeTruthy();
  });

  it('continues payment reconciliation in bounded batches', () => {
    const api = source('src/api/platform/commerce.ts');
    const page = source('src/views/tenant/commerce/index.vue');
    const zhLocale = JSON.parse(source('src/locales/langs/zh-CN/tenant.json'));
    const enLocale = JSON.parse(source('src/locales/langs/en-US/tenant.json'));

    expect(api).toContain('offset?: number');
    expect(api).toContain('hasMore: boolean');
    expect(page).toContain('reconcileOffset.value = res.nextOffset');
    expect(page).toContain('res.hasMore');
    expect(page).toContain('const reconciling = ref(false)');
    expect(page).toContain(':loading="reconciling"');
    expect(zhLocale.commerce.reconcileBatchComplete).toBeTruthy();
    expect(enLocale.commerce.reconcileBatchComplete).toBeTruthy();
  });
});
