import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";
import vantagePlugin from "./eslint/vantage-rules.mjs";

const eslintConfig = defineConfig([
  ...nextVitals,
  ...nextTs,
  // Override default ignores of eslint-config-next.
  globalIgnores([
    // Default ignores of eslint-config-next:
    ".next/**",
    "out/**",
    "build/**",
    "next-env.d.ts",
  ]),
  // Custom rule overrides
  {
    rules: {
      // Downgrade to warning: React patterns like form syncing with props,
      // mounting detection, and status-based resets are legitimate use cases.
      // We use eslint-disable comments for intentional cases.
      "react-hooks/set-state-in-effect": "warn",
    },
  },
  // Global Aelion Vantage guardrails — strictly enforced across ALL of frontend/src/**
  {
    files: ["src/**/*.{ts,tsx}"],
    plugins: {
      vantage: vantagePlugin,
    },
    rules: {
      "vantage/no-transition-all": "error",
      "vantage/no-bold-headings": "error",
      "vantage/no-uppercase-tracked": "error",
      "vantage/no-hardcoded-tailwind-hues": "error",
      "no-restricted-imports": [
        "error",
        {
          paths: [
            {
              name: "@/components/ui",
              message: "Legacy @/components/ui has been deleted. Import from '@/ui' instead.",
            },
            {
              name: "@/components/shell",
              message: "Legacy @/components/shell has been deleted. Import from '@/ui' instead.",
            },
            {
              name: "@/components/overview",
              message: "Legacy @/components/overview has been deleted. Import from '@/ui' instead.",
            },
          ],
          patterns: [
            {
              group: [
                "@/components/ui/*",
                "@/components/shell/*",
                "@/components/overview/*",
                "@/styles/*",
                "../*/ui/*",
                "../*/shell/*",
                "../*/overview/*",
              ],
              message: "Legacy UI/shell/overview/SCSS modules have been purged. Use '@/ui' and canonical --ae-* tokens instead.",
            },
          ],
        },
      ],
    },
  },
  // ANSI SGR 16-color terminal escape codes intentionally map raw terminal sequences to palette foregrounds.
  {
    files: ["src/lib/ansi.ts"],
    plugins: {
      vantage: vantagePlugin,
    },
    rules: {
      "vantage/no-hardcoded-tailwind-hues": "off",
    },
  },
]);

export default eslintConfig;
