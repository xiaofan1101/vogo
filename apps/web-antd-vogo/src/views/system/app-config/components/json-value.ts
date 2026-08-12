import { $t } from '#/locales';

type Translate = (key: string, params?: Record<string, unknown>) => string;

const defaultTranslate: Translate = (key, params) => $t(key, params ?? {});

function parseJsonConfigValue(value: string, translate: Translate) {
  if (!value.trim()) {
    throw new SyntaxError(translate('system.texts.jsonContentCannotBeEmpty'));
  }
  return JSON.parse(value) as unknown;
}

export function formatJsonConfigValue(value: string, translate: Translate = defaultTranslate) {
  return JSON.stringify(parseJsonConfigValue(value, translate), null, 2);
}

export function validateJsonConfigValue(value: string, translate: Translate = defaultTranslate) {
  if (!value.trim()) {
    return translate('system.texts.jsonContentCannotBeEmpty');
  }

  try {
    parseJsonConfigValue(value, translate);
    return undefined;
  } catch (error) {
    const detail =
      error instanceof Error ? error.message : translate('system.texts.unableToParseJsonContent');
    return translate('system.texts.jsonFormatErrorArg0', { arg0: detail });
  }
}
