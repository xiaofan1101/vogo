// 与后端 generator.SupportedQueryModes 一致，各组首项是类型变化时的默认查询方式。
const text = ['LIKE %...%', '=', '!=', 'IN', 'NOT IN', 'LIKE'];
const number = ['=', '!=', '>', '>=', '<', '<=', 'IN', 'NOT IN', 'BETWEEN'];

export function queryModes(goType: string, dbType: string): readonly string[] {
  // 可视化多选和多文件控件的表单值为字符串数组，底层仍是 JSON 列。
  if (/^jsonb?$/i.test(dbType)) return [];
  switch (goType) {
    case 'string': {
      return text;
    }
    case 'float64':
    case 'int':
    case 'int64': {
      return number;
    }
    case 'bool': {
      return ['='];
    }
    case '*gtime.Time': {
      return ['BETWEEN'];
    }
    default: {
      return [];
    }
  }
}

export function queryModeFor(goType: string, dbType: string, selected?: string) {
  const modes = queryModes(goType, dbType);
  // 新列未指定时使用类型默认值。保存过的空查询方式按后端 QueryModeOf 解释为等值。
  const mode = selected === '' ? '=' : selected;
  return mode && modes.includes(mode) ? mode : (modes[0] ?? '');
}
