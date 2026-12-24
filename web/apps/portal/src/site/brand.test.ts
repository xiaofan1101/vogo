import { expect, it } from 'vitest';

import { siteFavicon, siteLogo } from './brand';

it('falls back to the product mark only for the platform site', () => {
  const platform = { favicon: '', logo: '', tenantId: 'default' };
  expect(siteLogo(platform)).toBe('/site/logo.svg');
  expect(siteFavicon(platform)).toBe('/site/logo.svg');
  expect(siteLogo({ ...platform, logo: '/custom.png' })).toBe('/custom.png');

  const tenant = { favicon: '', logo: '', tenantId: 'nova' };
  expect(siteLogo(tenant)).toBe('');
  expect(siteFavicon(tenant)).toBe('');
  expect(siteFavicon({ ...tenant, logo: '/nova.png' })).toBe('/nova.png');
});
