import { readdirSync, readFileSync } from 'node:fs';
import { join, relative } from 'node:path';

import ts from 'typescript';
import { describe, expect, it } from 'vitest';

import { LIST_WIDTH } from '#/utils/list-column-width';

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
  return property.name.getText().replaceAll(/^['"]|['"]$/g, '');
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
      // 模板里直接写在 :columns="[...]" 上的列定义也要检查：漏写宽度的列会占满整行。
      const templateColumns = tableOpeningTags(source)
        .map((table) => /:columns="(\[[^"]*\])"/.exec(table.source)?.[1])
        .filter((value): value is string => Boolean(value))
        .map((value, index) => `const templateColumns${index} = ${value};`)
        .join('\n');
      const ast = ts.createSourceFile(
        file,
        `${script}\n${templateColumns}`,
        ts.ScriptTarget.Latest,
        true,
        ts.ScriptKind.TS,
      );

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
              // 列宽只能写像素：拖动列宽（components/resizable-table）要按像素计算，百分比宽度的列拖不动。
              const pixelWidth =
                ts.isPropertyAccessExpression(width.initializer) &&
                width.initializer.expression.getText(ast) === 'LIST_WIDTH'
                  ? LIST_WIDTH[width.initializer.name.text as keyof typeof LIST_WIDTH]
                  : Number(value);
              const isReasonablePixelWidth =
                Number.isFinite(pixelWidth) && pixelWidth >= 50 && pixelWidth <= 360;
              if (!isReasonablePixelWidth) {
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
