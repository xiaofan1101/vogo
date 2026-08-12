export type Locale = 'en-US' | 'zh-CN';

export const messages: Record<Locale, Record<string, string>> = {
  'en-US': {
    cancel: 'Cancel',
    actions: 'Actions',
    addRow: 'Add Row',
    collapse: 'Collapse',
    confirm: 'Confirm',
    expand: 'Expand',
    noData: 'No Data',
    prompt: 'Prompt',
    reset: 'Reset',
    submit: 'Submit',
    confirmTitle: 'Please Confirm',
  },
  'zh-CN': {
    cancel: '取消',
    actions: '操作',
    addRow: '添加一行',
    collapse: '收起',
    confirm: '确认',
    expand: '展开',
    noData: '暂无数据',
    prompt: '提示',
    reset: '重置',
    submit: '提交',
    confirmTitle: '请确认',
  },
};

export const getMessages = (locale: Locale) => messages[locale];
