import { describe, expect, it } from 'vitest';

import { csvCell, toCsv } from '../csv';

describe('csv', () => {
  it('quotes cells that contain commas, quotes or line breaks', () => {
    expect(csvCell('a,b')).toBe('"a,b"');
    expect(csvCell('say "hi"')).toBe('"say ""hi"""');
    expect(csvCell('line\nbreak')).toBe('"line\nbreak"');
    expect(csvCell('plain')).toBe('plain');
  });

  it('keeps Excel from running cells that start like a formula', () => {
    expect(csvCell('=SUM(A1:A2)')).toBe("'=SUM(A1:A2)");
    expect(csvCell('+cmd')).toBe("'+cmd");
    expect(csvCell('-x')).toBe("'-x");
    expect(csvCell('@user')).toBe("'@user");
    expect(csvCell('=1,2')).toBe(`"'=1,2"`);
  });

  it('leaves plain numbers alone, including signed ones', () => {
    expect(csvCell('-5')).toBe('-5');
    expect(csvCell('+86')).toBe('+86');
    expect(csvCell('3.14')).toBe('3.14');
  });

  it('starts with a byte order mark and ends every row with CRLF so Excel reads Chinese text', () => {
    expect(
      toCsv([
        ['名称', '状态'],
        ['张三', '启用'],
      ]),
    ).toBe('﻿名称,状态\r\n张三,启用\r\n');
  });
});
