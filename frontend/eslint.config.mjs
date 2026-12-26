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
  // Aelion Vantage guardrails — enforced as errors on @/ui (promoted globally in Wave F5)
  {
    files: ["src/ui/**/*.{ts,tsx}"],
    plugins: {
      vantage: vantagePlugin,
    },
    rules: {
      "vantage/no-transition-all": "error",
      "vantage/no-bold-headings": "error",
      "vantage/no-uppercase-tracked": "error",
      "vantage/no-hardcoded-tailwind-hues": "error",
    },
  },
]);

export default eslintConfig;
