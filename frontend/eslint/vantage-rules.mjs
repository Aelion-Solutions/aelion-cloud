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

const HARDCODED_HUE_TOKEN_REGEX = new RegExp(
  `^(?:bg|text|border|ring|outline|from|via|to|fill|stroke|decoration|accent|caret|divide|shadow)-(?:${TAILWIND_HUES})-(?:50|100|200|300|400|500|600|700|800|900|950)(?:\\/\\d+)?$`,
);

const BOLD_WEIGHT_TOKEN_REGEX = /^(?:font-(?:bold|extrabold|black)|font-\[(?:700|800|900)\])$/;
const UPPERCASE_OR_TRACKING_TOKEN_REGEX = /^(?:uppercase|tracking-(?:wide|wider|widest))$/;

/**
 * Split a class-name string into individual utility base tokens (linear time, zero ReDoS),
 * stripping any Tailwind variant prefixes (e.g. `hover:dark:bg-blue-500` -> `bg-blue-500`).
 */
function extractUtilityTokens(value) {
  const parts = value.split(/[\s"'`]+/);
  const tokens = [];
  for (const part of parts) {
    if (!part) continue;
    const colonIdx = part.lastIndexOf(':');
    const base = colonIdx >= 0 ? part.slice(colonIdx + 1) : part;
    if (base) {
      tokens.push({ raw: part, base });
    }
  }
  return tokens;
}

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
      if (extractUtilityTokens(value).some((t) => t.base === 'transition-all')) {
        context.report({ node, messageId: 'avoidTransitionAll' });
      }
    });
  },
};

const noBoldHeadings = {
  meta: {
    type: 'problem',
    docs: {
      description:
        'Disallow font-bold / font-extrabold / font-black (Vantage uses weights 400, 500, and 600 only).',
    },
    schema: [],
    messages: {
      avoidBoldWeight:
        'Avoid bold weights (700/800/900). Use "font-medium" (500) or "font-semibold" (600) per Vantage typography rules.',
    },
  },
  create(context) {
    return inspectStringNodes(context, (node, value) => {
      if (extractUtilityTokens(value).some((t) => BOLD_WEIGHT_TOKEN_REGEX.test(t.base))) {
        context.report({ node, messageId: 'avoidBoldWeight' });
      }
    });
  },
};

const UPPERCASE_PROSE_REGEX = /\buppercase\s+(?:letter|letters|character|characters)\b/i;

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
      if (UPPERCASE_PROSE_REGEX.test(value)) return;
      if (extractUtilityTokens(value).some((t) => UPPERCASE_OR_TRACKING_TOKEN_REGEX.test(t.base))) {
        context.report({ node, messageId: 'avoidUppercaseTracked' });
      }
    });
  },
};

const noHardcodedTailwindHues = {
  meta: {
    type: 'problem',
    docs: {
      description:
        'Disallow hardcoded Tailwind color palette utilities; use canonical --ae-* design tokens.',
    },
    schema: [],
    messages: {
      avoidHardcodedHue:
        'Avoid hardcoded Tailwind palette hues ("{{match}}"). Use canonical --ae-* semantic tokens instead.',
    },
  },
  create(context) {
    return inspectStringNodes(context, (node, value) => {
      const hit = extractUtilityTokens(value).find((t) => HARDCODED_HUE_TOKEN_REGEX.test(t.base));
      if (hit) {
        context.report({
          node,
          messageId: 'avoidHardcodedHue',
          data: { match: hit.raw },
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
