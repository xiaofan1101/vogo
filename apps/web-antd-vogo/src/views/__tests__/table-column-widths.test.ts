import { readdirSync, readFileSync } from 'node:fs';
import { join, relative } from 'node:path';

import ts from 'typescript';
import { describe, expect, it } from 'vitest';

const viewsRoot = join(process.cwd(), 'apps/web-antd-vogo/src/views');

function listVueFiles(directory: string): string[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name);
    if (entry.isDirectory()) {
      return listVueFiles(path);
    }
    return entry.name.endsWith('.vue') ? [path] : [];
  });
}

function propertyName(property: ts.ObjectLiteralElementLike) {
  if (!property.name) {
    return '';
  }
  return property.name.getText().replace(/^['"]|['"]$/g, '');
}

function columnOwner(node: ts.Node) {
  let current = node.parent;
  while (current) {
    if (ts.isVariableDeclaration(current) && /column/i.test(current.name.getText())) {
      return current.name.getText();
    }
    current = current.parent;
  }
  return '';
}

function tableOpeningTags(source: string) {
  const tags: Array<{ index: number; source: string }> = [];
  for (const tagName of ['<a-table', '<Table']) {
    let offset = 0;
    while ((offset = source.indexOf(tagName, offset)) >= 0) {
      if (tagName === '<Table' && !/[\s/>]/.test(source[offset + tagName.length] ?? '')) {
        offset += tagName.length;
        continue;
      }
      let quote = '';
      let end = offset;
      for (; end < source.length; end += 1) {
        const character = source[end];
        if (quote) {
          if (character === quote && source[end - 1] !== '\\') {
            quote = '';
          }
        } else if (character === '"' || character === "'") {
          quote = character;
        } else if (character === '>') {
          break;
        }
      }
      tags.push({ index: offset, source: source.slice(offset, end + 1) });
      offset = end + 1;
    }
  }
  return tags;
}

function hasBusinessTable(source: string) {
  return source.includes('<a-table') || source.includes('<Table');
}

describe('table column widths', () => {
  it('gives every business table column an explicit width', () => {
    const invalidWidths: string[] = [];
    const missingWidths: string[] = [];

    for (const file of listVueFiles(viewsRoot)) {
      const source = readFileSync(file, 'utf8');
      if (!hasBusinessTable(source)) {
        continue;
      }

      const script = [...source.matchAll(/<script[^>]*>([\s\S]*?)<\/script>/g)]
        .map((match) => match[1])
        .join('\n');
      const ast = ts.createSourceFile(file, script, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);

      function visit(node: ts.Node) {
        if (ts.isObjectLiteralExpression(node)) {
          const names = new Set(node.properties.map(propertyName));
          const owner = columnOwner(node);
          if (owner && names.has('title') && (names.has('dataIndex') || names.has('key'))) {
            const identity = node.properties.find((property) => {
              const name = propertyName(property);
              return name === 'dataIndex' || name === 'key';
            });
            const position = ast.getLineAndCharacterOfPosition(node.getStart(ast));
            const label = `${relative(viewsRoot, file)}:${position.line + 1} ${owner} ${identity?.getText(ast) ?? ''}`;
            const width = node.properties.find((property) => propertyName(property) === 'width');
            if (!width) {
              missingWidths.push(label);
            } else if (ts.isPropertyAssignment(width)) {
              const value = width.initializer.getText(ast).replaceAll("'", '');
              const pixelWidth = Number(value);
              const percentWidth = value.endsWith('%') ? Number(value.slice(0, -1)) : Number.NaN;
              const isReasonablePixelWidth =
                Number.isFinite(pixelWidth) && pixelWidth >= 50 && pixelWidth <= 360;
              const isReasonablePercentWidth =
                Number.isFinite(percentWidth) && percentWidth >= 5 && percentWidth <= 40;
              if (!isReasonablePixelWidth && !isReasonablePercentWidth) {
                invalidWidths.push(`${label} ${width.getText(ast)}`);
              }
            } else {
              invalidWidths.push(`${label} ${width.getText(ast)}`);
            }
          }
        }
        ts.forEachChild(node, visit);
      }

      visit(ast);
    }

    expect(missingWidths, missingWidths.join('\n')).toEqual([]);
    expect(invalidWidths, invalidWidths.join('\n')).toEqual([]);
  });

  it('preserves configured widths with horizontal scrolling when needed', () => {
    const missingScroll: string[] = [];

    for (const file of listVueFiles(viewsRoot)) {
      const source = readFileSync(file, 'utf8');
      for (const table of tableOpeningTags(source)) {
        if (!table.source.includes(':scroll=') && !table.source.includes('table-layout="fixed"')) {
          const line = source.slice(0, table.index).split('\n').length;
          missingScroll.push(`${relative(viewsRoot, file)}:${line}`);
        }
      }
    }

    expect(missingScroll, missingScroll.join('\n')).toEqual([]);
  });
});
