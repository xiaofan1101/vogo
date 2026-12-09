import type { GenerateConfig } from 'ant-design-vue/es/vc-picker/generate';
import type { Dayjs } from 'dayjs';

import { getCurrentTimezone } from '@vben/utils';

import dayjsGenerateConfig from 'ant-design-vue/es/vc-picker/generate/dayjs';
import dayjs from 'dayjs';

type PickerConfig = GenerateConfig<Dayjs>;
type PickerValue = Parameters<PickerConfig['toDate']>[0];
type PickerItem = Dayjs | null | string | undefined;

interface ZonedDate {
  date: Dayjs;
  timezone: string;
}

// 换算要经过 Intl（每次约 30 微秒），日期面板每渲染一次要读几百次日期，按实例记住换算结果。
const zonedDates = new WeakMap<Dayjs, ZonedDate>();
// 值格式里的偏移（Z、ZZ）和时间戳（X、x）记号，方括号里是原样输出的文字。
const OFFSET_TOKENS = /[XZ]/i;
const LITERAL_TEXT = /\[[^\]]*\]/g;

function remember(date: Dayjs, timezone: string): Dayjs {
  zonedDates.set(date, { date, timezone });
  return date;
}

/** 同一时刻，换成按界面时区的日期和钟点。 */
function sameInstant(date: Dayjs): Dayjs {
  const timezone = getCurrentTimezone();
  const zoned = zonedDates.get(date);
  if (zoned?.timezone === timezone) return zoned.date;
  if (!date.isValid()) return date;
  const result = remember(date.tz(timezone), timezone);
  zonedDates.set(date, { date: result, timezone });
  return result;
}

/**
 * 同样的日期和钟点，按界面时区：用于不带偏移的文字和选择器改过年月日时分秒的结果，
 * 夏令时前后偏移不同，要按新的日期重算偏移。
 * 传入的必须是刚算出来的新实例：dayjs 保留钟点换到零偏移时区（如 UTC）时会改动原实例。
 */
function sameClock(date: Dayjs): Dayjs {
  const timezone = getCurrentTimezone();
  return date.isValid() ? remember(date.tz(timezone, true), timezone) : date;
}

function hasOffset(format: string): boolean {
  return OFFSET_TOKENS.test(format.replaceAll(LITERAL_TEXT, ''));
}

function readParsed(date: Dayjs, format: string): Dayjs {
  return hasOffset(format) ? sameInstant(date) : sameClock(date);
}

function mapValue<T>(value: PickerValue, map: (item: PickerItem) => T): T | T[] {
  return Array.isArray(value) ? value.map((item) => map(item)) : map(value);
}

function createTimezoneConfig(base: PickerConfig): PickerConfig {
  const read =
    <T>(get: (date: Dayjs) => T) =>
    (date: Dayjs) =>
      get(sameInstant(date));
  const write =
    (set: (date: Dayjs, value: number) => Dayjs) =>
    (date: Dayjs, value: number): Dayjs =>
      sameClock(set(sameInstant(date), value));

  return {
    ...base,
    getNow: () => sameInstant(dayjs()),
    getFixedDate: (fixed) => sameClock(base.getFixedDate(fixed)),
    getEndDate: (date) => sameClock(base.getEndDate(sameInstant(date))),
    getWeekDay: read(base.getWeekDay),
    getYear: read(base.getYear),
    getMonth: read(base.getMonth),
    getDate: read(base.getDate),
    getHour: read(base.getHour),
    getMinute: read(base.getMinute),
    getSecond: read(base.getSecond),
    addYear: write(base.addYear),
    addMonth: write(base.addMonth),
    addDate: write(base.addDate),
    setYear: write(base.setYear),
    setMonth: write(base.setMonth),
    setDate: write(base.setDate),
    setHour: write(base.setHour),
    setMinute: write(base.setMinute),
    setSecond: write(base.setSecond),
    toDate: (value, valueFormat) =>
      mapValue(value, (item) => {
        if (!item) return null;
        const date = base.toDate(item, valueFormat) as Dayjs;
        return typeof item === 'string' ? readParsed(date, valueFormat) : sameInstant(date);
      }) as Dayjs | Dayjs[],
    toString: (value, valueFormat) =>
      base.toString(
        mapValue(value, (item) => (dayjs.isDayjs(item) ? sameInstant(item) : item)) as PickerValue,
        valueFormat,
      ),
    locale: {
      ...base.locale,
      getWeekFirstDate: (locale, date) =>
        sameClock(base.locale.getWeekFirstDate(locale, sameInstant(date))),
      getWeek: (locale, date) => base.locale.getWeek(locale, sameInstant(date)),
      format: (locale, date, format) => base.locale.format(locale, sameInstant(date), format),
      parse: (locale, text, formats) => {
        const date = base.locale.parse(locale, text, formats);
        return date && readParsed(date, formats.join(' '));
      },
    },
  };
}

let installed = false;

/**
 * 让 Ant Design Vue 的日期、时间选择器按界面时区（偏好设置里可改）显示、选择和收发，
 * 与 formatDateTime 显示的钟点一致；默认它们按浏览器时区，两者不同时会差几个小时。
 *
 * 所有日期类选择器（全局注册的 a-date-picker、表单适配器里的、页面直接引入的）共用同一份
 * dayjs 配置，这里在原配置上换掉取「现在」、解析、读写年月日时分秒和格式化这几处：
 * - 带偏移的值（YYYY-MM-DDTHH:mm:ssZ）和传入的 Dayjs 按同一时刻换算，发出的 RFC 3339 带界面时区的偏移；
 * - 不带偏移的值（如 YYYY-MM-DD、HH:mm:ss）和输入框里打的字是界面上的钟点，原样按界面时区理解，
 *   只选日期的选择器收发的文字不变，只是「今天」按界面时区算。
 */
export function setupDatePickerTimezone(): void {
  if (installed) return;
  installed = true;
  const base: PickerConfig = { ...dayjsGenerateConfig, locale: { ...dayjsGenerateConfig.locale } };
  const { locale, ...config } = createTimezoneConfig(base);
  // 选择器组件在创建时拿到的是这个配置对象本身，只能原地替换其中的函数。
  Object.assign(dayjsGenerateConfig, config);
  Object.assign(dayjsGenerateConfig.locale, locale);
}
