import { defineConfig } from 'vitest/config'
import { resolve } from 'path'

export default defineConfig({
  resolve: {
    alias: {
      '@aelion/shared': resolve(import.meta.dirname, 'src/index.ts'),
    },
  },
  test: {
    globals: true,
    environment: 'node',
    include: ['tests/**/*.test.ts'],
    coverage: {
      provider: 'v8',
      reporter: [
        'text',
        'html',
        'json',
        ['lcov', { projectRoot: resolve(import.meta.dirname, '..') }],
      ],
      include: ['src/**/*.ts'],
      exclude: [
        'src/**/*.d.ts',
        'src/index.ts',
        'src/**/index.ts',
        'src/generated/**',
        'src/project.ts',
      ],
    },
  },
})
