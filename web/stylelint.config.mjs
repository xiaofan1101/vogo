export default {
  extends: ['@vben/stylelint-config'],
  overrides: [
    {
      // Loaded by <style scoped src> and compiled with Vue's scoped CSS syntax.
      files: ['apps/web-antd-vogo/src/views/monitor/overview/overview.css'],
      rules: {
        'selector-pseudo-class-no-unknown': [
          true,
          { ignorePseudoClasses: ['global', 'deep'] },
        ],
      },
    },
  ],
  root: true,
};
