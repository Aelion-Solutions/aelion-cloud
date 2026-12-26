/**
 * Aelion Vantage ESLint rules — enforces zero-slop UI discipline across `@/ui`
 * (and ready to flip global across `frontend/src/**` in Wave F5).
 *
 * Rules:
 * - vantage/no-transition-all
 * - vantage/no-bold-headings
 * - vantage/no-uppercase-tracked
 * - vantage/no-hardcoded-tailwind-hues
 */

const TAILWIND_HUES =
  'slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose';

const HARDCODED_HUE_REGEX = new RegExp(
  `(?:^|[\\s"'\\\`])(?:[a-z0-9\\[\\]\\-_.:/]+:)*(?:bg|text|border|ring|outline|from|via|to|fill|stroke|decoration|accent|caret|divide|shadow)-(?:${TAILWIND_HUES})-(?:50|100|200|300|400|500|600|700|800|900|950)(?:\\/\\d+)?(?=$|[\\s"'\\\`])`,
);

const TRANSITION_ALL_REGEX = /(?:^|[\s"'`])(?:[a-z0-9[\]\-_.:/]+:)*transition-all(?=$|[\s"'`])/;

const BOLD_WEIGHT_REGEX =
  /(?:^|[\s"'`])(?:[a-z0-9[\]\-_.:/]+:)*(?:font-(?:bold|extrabold|black)|font-\[(?:700|800|900)\])(?=$|[\s"'`])/;

const UPPERCASE_CLASS_REGEX = /(?:^|[\s"'`])(?:[a-z0-9[\]\-_.:/]+:)*uppercase(?=$|[\s"'`])/;
const TRACKING_CLASS_REGEX =
  /(?:^|[\s"'`])(?:[a-z0-9[\]\-_.:/]+:)*tracking-(?:wide|wider|widest)(?=$|[\s"'`])/;

function inspectStringNodes(context, checkValue) {
  return {
    Literal(node) {
      if (typeof node.value === 'string' && node.value.length > 0) {
        checkValue(node, node.value);
      }
    },
    TemplateElement(node) {
      const value = node.value?.cooked ?? node.value?.raw ?? '';
      if (value.length > 0) {
        checkValue(node, value);
      }
    },
  };
}

const noTransitionAll = {
  meta: {
    type: 'problem',
    docs: {
      description: 'Disallow Tailwind transition-all; specify explicit transitioned properties.',
    },
    schema: [],
    messages: {
      avoidTransitionAll:
        'Avoid "transition-all". Use explicit properties such as "transition-[color,background-color,border-color,opacity]".',
    },
  },
  create(context) {
    return inspectStringNodes(context, (node, value) => {
      if (TRANSITION_ALL_REGEX.test(value)) {
        context.report({ node, messageId: 'avoidTransitionAll' });
      }
    });
  },
};

const noBoldHeadings = {
  meta: {
    type: 'problem',
    docs: {
      description: 'Disallow font-bold / font-extrabold / font-black (Vantage uses weights 400, 500, and 600 only).',
    },
    schema: [],
    messages: {
      avoidBoldWeight:
        'Avoid bold weights (700/800/900). Use "font-medium" (500) or "font-semibold" (600) per Vantage typography rules.',
    },
  },
  create(context) {
    return inspectStringNodes(context, (node, value) => {
      if (BOLD_WEIGHT_REGEX.test(value)) {
        context.report({ node, messageId: 'avoidBoldWeight' });
      }
    });
  },
};

const noUppercaseTracked = {
  meta: {
    type: 'problem',
    docs: {
      description: 'Disallow uppercase tracked labels; Vantage uses sentence case everywhere.',
    },
    schema: [],
    messages: {
      avoidUppercaseTracked:
        'Avoid uppercase / wide-tracked labels. Use sentence case per Vantage copy discipline.',
    },
  },
  create(context) {
    return inspectStringNodes(context, (node, value) => {
      if (UPPERCASE_CLASS_REGEX.test(value) || TRACKING_CLASS_REGEX.test(value)) {
        context.report({ node, messageId: 'avoidUppercaseTracked' });
      }
    });
  },
};

const noHardcodedTailwindHues = {
  meta: {
    type: 'problem',
    docs: {
      description: 'Disallow hardcoded Tailwind color palette utilities; use canonical --ae-* design tokens.',
    },
    schema: [],
    messages: {
      avoidHardcodedHue:
        'Avoid hardcoded Tailwind palette hues ("{{match}}"). Use canonical --ae-* semantic tokens instead.',
    },
  },
  create(context) {
    return inspectStringNodes(context, (node, value) => {
      const match = HARDCODED_HUE_REGEX.exec(value);
      if (match) {
        context.report({
          node,
          messageId: 'avoidHardcodedHue',
          data: { match: match[0].trim() },
        });
      }
    });
  },
};

export const vantagePlugin = {
  meta: {
    name: 'vantage',
    version: '1.0.0',
  },
  rules: {
    'no-transition-all': noTransitionAll,
    'no-bold-headings': noBoldHeadings,
    'no-uppercase-tracked': noUppercaseTracked,
    'no-hardcoded-tailwind-hues': noHardcodedTailwindHues,
  },
};

export default vantagePlugin;
