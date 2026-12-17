import { describe, expect, it, vi } from 'vitest';

import { validateEditorForm } from '../validate-editor-form';

describe('editor validation from a fixed footer', () => {
  it('reveals the tab containing the invalid fields before scrolling to the first one', async () => {
    const showFields = vi.fn();
    const form = {
      scrollToField: vi.fn(),
      validateFields: vi.fn().mockRejectedValue({
        errorFields: [{ name: ['contact', 'email'] }, { name: ['roleIds'] }],
      }),
    };
    expect(await validateEditorForm(form, showFields)).toBe(false);
    expect(showFields).toHaveBeenCalledBefore(form.scrollToField);
    expect(form.scrollToField).toHaveBeenCalledExactlyOnceWith(
      ['contact', 'email'],
      expect.anything(),
    );
  });

  it('keeps the current tab on success or a superseded validation and refuses an absent form', async () => {
    const showFields = vi.fn();
    const form = {
      scrollToField: vi.fn(),
      validateFields: vi
        .fn()
        .mockResolvedValueOnce({})
        .mockRejectedValueOnce({
          errorFields: [{ name: ['username'] }],
          outOfDate: true,
        }),
    };
    expect(await validateEditorForm(form, showFields)).toBe(true);
    expect(await validateEditorForm(form, showFields)).toBe(false);
    expect(await validateEditorForm(undefined, showFields)).toBe(false);
    expect(showFields).not.toHaveBeenCalled();
    expect(form.scrollToField).not.toHaveBeenCalled();
  });
});
