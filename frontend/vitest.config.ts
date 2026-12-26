import { defineConfig } from 'vitest/config'
import path from 'path'

export default defineConfig({
  test: {
    globals: true,
    environment: 'jsdom',
    include: ['tests/**/*.test.{ts,tsx}'],
    exclude: ['tests/e2e/**'],
    coverage: {
      provider: 'v8',
      reporter: [
        'text',
        'html',
        'json',
        ['lcov', { projectRoot: path.resolve(import.meta.dirname, '..') }],
      ],
      include: ['src/**/*.{ts,tsx}'],
      exclude: [
        'src/**/*.d.ts',
        'src/**/index.ts',
        'src/components/ui/**',
        'src/app/docs/**',
      ],
    },
    setupFiles: ['tests/vitest.mocks.ts', 'tests/setup.ts'],
    testTimeout: 10000,
  },
  resolve: {
    alias: {
      '@': path.resolve(import.meta.dirname, 'src'),
      '@openapi': path.resolve(import.meta.dirname, '../openapi'),
    },
  },
})
