import { describe, expect, it, vi } from 'vitest';

import {
  galleryNameFromFile,
  galleryUploadProblem,
  isGalleryListStale,
} from '../system/gallery/gallery-image';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));

const MB = 1024 * 1024;

describe('gallery upload precheck', () => {
  it('accepts jpg, jpeg, png and webp images up to exactly 5 MB', () => {
    for (const name of ['a.jpg', 'b.JPEG', 'c.png', 'd.WebP']) {
      expect(galleryUploadProblem({ name, size: 5 * MB }), name).toBeUndefined();
    }
  });

  it('rejects images larger than 5 MB', () => {
    expect(galleryUploadProblem({ name: 'big.png', size: 5 * MB + 1 })).toBe('tooLarge');
  });

  it('rejects other formats and files without an extension', () => {
    expect(galleryUploadProblem({ name: 'anim.gif', size: 10 })).toBe('extension');
    expect(galleryUploadProblem({ name: 'photo.png.svg', size: 10 })).toBe('extension');
    expect(galleryUploadProblem({ name: 'noext', size: 10 })).toBe('extension');
  });
});

describe('gallery image name prefill', () => {
  it('uses the file name without its extension', () => {
    expect(galleryNameFromFile('  Mountain lake.final.JPG')).toBe('Mountain lake.final');
    expect(galleryNameFromFile('noext')).toBe('noext');
  });

  it('caps the name at 64 characters, counting each emoji or CJK character once', () => {
    const name = galleryNameFromFile(`${'山'.repeat(63)}🌄🌄.png`);
    expect([...name]).toHaveLength(64);
    expect(name.endsWith('🌄')).toBe(true);
  });
});

describe('gallery signed url expiry', () => {
  const now = 1_000_000 * 1000;

  it('treats the list as stale within 30 seconds of the earliest expiry', () => {
    const items = [{ expiresAt: 1_000_000 + 600 }, { expiresAt: 1_000_000 + 29 }];
    expect(isGalleryListStale(items, now)).toBe(true);
  });

  it('keeps the list while every url is valid for more than 30 seconds', () => {
    expect(isGalleryListStale([{ expiresAt: 1_000_000 + 31 }], now)).toBe(false);
  });

  it('ignores images without a signed url', () => {
    expect(isGalleryListStale([{ expiresAt: 0 }], now)).toBe(false);
    expect(isGalleryListStale([], now)).toBe(false);
  });
});
