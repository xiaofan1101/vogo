import { describe, expect, it } from 'vitest';

import { uploadProblem } from '../system/attachment/upload-check';

const limits = { allowedExt: ['.png', '.pdf'], maxSizeMb: 1 };

function file(name: string, size: number) {
  return { name, size };
}

describe('attachment upload precheck', () => {
  it('accepts files within the server limits', () => {
    expect(uploadProblem(file('logo.PNG', 1024), limits)).toBeUndefined();
  });

  it('rejects files larger than the size limit', () => {
    expect(uploadProblem(file('big.pdf', 2 * 1024 * 1024), limits)).toBe('tooLarge');
  });

  it('rejects extensions the server does not allow', () => {
    expect(uploadProblem(file('script.html', 10), limits)).toBe('extension');
    expect(uploadProblem(file('noext', 10), limits)).toBe('extension');
  });

  it('allows any extension when the server sets no list', () => {
    expect(
      uploadProblem(file('script.html', 10), { allowedExt: [], maxSizeMb: 1 }),
    ).toBeUndefined();
  });
});
