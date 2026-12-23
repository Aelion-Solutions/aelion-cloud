import { describe, expect, it } from 'vitest';
import {
  computeNodeMatrix,
  computeQualityPlan,
  computeTestBlocks,
  isTestOnlyChange,
  planTestBlocks,
  readChangedFlags,
  resolveFullSuite,
} from '../../scripts/ci-test-blocks.mjs';

const ALL_BLOCKS = ['shared', 'backend', 'frontend', 'daemon'];

const PLANNER_ENV_KEYS = [
  'CI_FULL_SUITE',
  'CHANGED_PROTO',
  'CHANGED_SPEC',
  'CHANGED_SHARED',
  'CHANGED_BACKEND',
  'CHANGED_FRONTEND',
  'CHANGED_DAEMON',
  'CHANGED_SHARED_SRC',
  'CHANGED_SHARED_TESTS',
  'CHANGED_BACKEND_SRC',
  'CHANGED_BACKEND_TESTS',
  'CHANGED_FRONTEND_SRC',
  'CHANGED_FRONTEND_TESTS',
  'CHANGED_DAEMON_SRC',
  'CHANGED_DAEMON_TESTS',
  'CHANGED_ROOT',
  'CHANGED_CI',
];

function withEnv(vars, fn) {
  const keys = [...new Set([...PLANNER_ENV_KEYS, ...Object.keys(vars)])];
  const previous = {};
  for (const key of keys) {
    previous[key] = process.env[key];
  }
  for (const key of PLANNER_ENV_KEYS) {
    delete process.env[key];
  }
  for (const [key, value] of Object.entries(vars)) {
    process.env[key] = value;
  }
  try {
    fn();
  } finally {
    for (const key of keys) {
      if (previous[key] === undefined) {
        delete process.env[key];
      } else {
        process.env[key] = previous[key];
      }
    }
  }
}

describe('computeTestBlocks', () => {
  describe('full suite', () => {
    it('runs every block when CI_FULL_SUITE is true (master/release gate)', () => {
      withEnv(
        {
          CI_FULL_SUITE: 'true',
          // Path filters must not shrink the full suite.
          CHANGED_FRONTEND: 'true',
        },
        () => {
          expect(computeTestBlocks()).toEqual(ALL_BLOCKS);
        },
      );
    });

    it('runs every block when options.fullSuite is true', () => {
      withEnv({ CI_FULL_SUITE: 'false', CHANGED_FRONTEND: 'true' }, () => {
        expect(computeTestBlocks({ fullSuite: true })).toEqual(ALL_BLOCKS);
      });
    });
  });

  describe('path-filtered (devel / non-full suite)', () => {
    it('runs only frontend tests for frontend-only changes', () => {
      withEnv(
        {
          CI_FULL_SUITE: 'false',
          CHANGED_FRONTEND: 'true',
        },
        () => {
          expect(computeTestBlocks()).toEqual(['frontend']);
        },
      );
    });

    it('runs only daemon tests for daemon-only changes', () => {
      withEnv(
        {
          CI_FULL_SUITE: 'false',
          CHANGED_DAEMON: 'true',
        },
        () => {
          expect(computeTestBlocks()).toEqual(['daemon']);
        },
      );
    });

    it('runs only backend suite when backend src changes', () => {
      withEnv(
        {
          CI_FULL_SUITE: 'false',
          CHANGED_BACKEND: 'true',
        },
        () => {
          expect(computeTestBlocks()).toEqual(['backend']);
        },
      );
    });

    it('runs only backend when only backend tests change', () => {
      withEnv({ CI_FULL_SUITE: 'false' }, () => {
        expect(
          computeTestBlocks({
            fullSuite: false,
            backendTests: true,
            backendSrc: false,
          }),
        ).toEqual(['backend']);
      });
    });

    it('runs only shared when only shared tests change', () => {
      withEnv({ CI_FULL_SUITE: 'false' }, () => {
        expect(
          computeTestBlocks({
            fullSuite: false,
            sharedTests: true,
            sharedSrc: false,
          }),
        ).toEqual(['shared']);
      });
    });

    it('runs only backend when backend src and tests both change', () => {
      withEnv({ CI_FULL_SUITE: 'false' }, () => {
        expect(
          computeTestBlocks({
            fullSuite: false,
            backendSrc: true,
            backendTests: true,
          }),
        ).toEqual(['backend']);
      });
    });

    it('dedupes when frontend and backend both change', () => {
      withEnv(
        {
          CI_FULL_SUITE: 'false',
          CHANGED_BACKEND: 'true',
          CHANGED_FRONTEND: 'true',
        },
        () => {
          expect(computeTestBlocks()).toEqual(['backend', 'frontend']);
        },
      );
    });

    it('runs all blocks when shared src changes', () => {
      withEnv(
        {
          CI_FULL_SUITE: 'false',
          CHANGED_SHARED: 'true',
        },
        () => {
          expect(computeTestBlocks()).toEqual(ALL_BLOCKS);
        },
      );
    });

    it('runs all blocks when proto changes', () => {
      withEnv(
        {
          CI_FULL_SUITE: 'false',
          CHANGED_PROTO: 'true',
        },
        () => {
          expect(computeTestBlocks()).toEqual(ALL_BLOCKS);
        },
      );
    });

    it('runs all blocks when TypeSpec sources change', () => {
      withEnv(
        {
          CI_FULL_SUITE: 'false',
          CHANGED_SPEC: 'true',
        },
        () => {
          expect(computeTestBlocks()).toEqual(ALL_BLOCKS);
        },
      );
    });

    it('runs all blocks when root tooling changes', () => {
      withEnv(
        {
          CI_FULL_SUITE: 'false',
          CHANGED_ROOT: 'true',
        },
        () => {
          expect(computeTestBlocks()).toEqual(ALL_BLOCKS);
        },
      );
    });

    it('runs all blocks when CI workflow files change', () => {
      withEnv(
        {
          CI_FULL_SUITE: 'false',
          CHANGED_CI: 'true',
        },
        () => {
          expect(computeTestBlocks()).toEqual(ALL_BLOCKS);
        },
      );
    });

    it('returns no blocks for unrelated changes', () => {
      withEnv({ CI_FULL_SUITE: 'false' }, () => {
        expect(computeTestBlocks()).toEqual([]);
      });
    });

    it('treats options.fullSuite false as path-filtered even if env says full', () => {
      withEnv({ CI_FULL_SUITE: 'true', CHANGED_FRONTEND: 'true' }, () => {
        expect(computeTestBlocks({ fullSuite: false })).toEqual(['frontend']);
      });
    });
  });
});

describe('isTestOnlyChange / computeQualityPlan', () => {
  it('detects backend-tests-only as test-only', () => {
    withEnv({ CI_FULL_SUITE: 'false' }, () => {
      const flags = readChangedFlags({
        backendTests: true,
        backendSrc: false,
      });
      expect(isTestOnlyChange(flags)).toBe(true);
    });
  });

  it('skips quality for docs-only / unrelated changes', () => {
    withEnv({ CI_FULL_SUITE: 'false' }, () => {
      const plan = computeQualityPlan();
      expect(plan.run_quality).toBe(false);
      expect(plan.run_build).toBe(false);
      expect(plan.run_proto).toBe(false);
    });
  });

  it('slims quality for backend-tests-only (no build, no shared typecheck)', () => {
    withEnv({ CI_FULL_SUITE: 'false' }, () => {
      const plan = computeQualityPlan({
        fullSuite: false,
        backendTests: true,
        backendSrc: false,
      });
      expect(plan.run_quality).toBe(true);
      expect(plan.run_backend).toBe(true);
      expect(plan.run_frontend).toBe(false);
      expect(plan.run_daemon).toBe(false);
      expect(plan.run_shared).toBe(false);
      expect(plan.run_build).toBe(false);
      expect(plan.need_shared_build).toBe(true);
      expect(plan.need_go).toBe(true);
    });
  });

  it('limits daemon-only changes to daemon quality', () => {
    withEnv({ CI_FULL_SUITE: 'false', CHANGED_DAEMON: 'true' }, () => {
      const plan = computeQualityPlan();
      expect(plan.run_quality).toBe(true);
      expect(plan.run_daemon).toBe(true);
      expect(plan.run_backend).toBe(false);
      expect(plan.run_frontend).toBe(false);
      expect(plan.run_shared).toBe(false);
      expect(plan.run_proto).toBe(false);
      expect(plan.need_go).toBe(true);
    });
  });

  it('limits frontend-only changes to frontend quality', () => {
    withEnv({ CI_FULL_SUITE: 'false', CHANGED_FRONTEND: 'true' }, () => {
      const plan = computeQualityPlan();
      expect(plan.run_frontend).toBe(true);
      expect(plan.run_shared).toBe(true);
      expect(plan.run_backend).toBe(false);
      expect(plan.run_daemon).toBe(false);
      expect(plan.need_shared_build).toBe(true);
    });
  });

  it('runs proto sync when proto changes', () => {
    withEnv({ CI_FULL_SUITE: 'false', CHANGED_PROTO: 'true' }, () => {
      const plan = computeQualityPlan();
      expect(plan.run_proto).toBe(true);
      expect(plan.need_go).toBe(true);
      expect(plan.run_shared).toBe(true);
      expect(plan.run_backend).toBe(true);
      expect(plan.run_frontend).toBe(true);
      expect(plan.run_daemon).toBe(true);
    });
  });

  it('runs hygiene and proto sync when only TypeSpec sources change', () => {
    withEnv({ CI_FULL_SUITE: 'false', CHANGED_SPEC: 'true' }, () => {
      const plan = computeQualityPlan();
      expect(plan.run_quality).toBe(true);
      expect(plan.run_proto).toBe(true);
      expect(plan.run_build).toBe(true);
      expect(plan.need_go).toBe(true);
    });
  });

  it('enables everything on the master/release gate', () => {
    withEnv({ CI_FULL_SUITE: 'true' }, () => {
      const plan = computeQualityPlan();
      expect(plan.run_quality).toBe(true);
      expect(plan.run_proto).toBe(true);
      expect(plan.run_backend).toBe(true);
      expect(plan.run_frontend).toBe(true);
      expect(plan.run_daemon).toBe(true);
      expect(plan.run_build).toBe(true);
    });
  });
});

describe('computeNodeMatrix', () => {
  it('always uses Node 24 for the primary package matrix', () => {
    withEnv({ CI_FULL_SUITE: 'false' }, () => {
      expect(computeNodeMatrix()).toEqual(['24']);
    });
    withEnv({ CI_FULL_SUITE: 'true' }, () => {
      expect(computeNodeMatrix()).toEqual(['24']);
    });
  });
});

describe('planTestBlocks full_suite flag', () => {
  it('keeps full_suite false when path fan-out selects all blocks on devel', () => {
    withEnv({ CI_FULL_SUITE: 'false', CHANGED_CI: 'true' }, () => {
      const plan = planTestBlocks();
      expect(plan.blocks).toEqual(ALL_BLOCKS);
      expect(plan.full_suite).toBe('false');
      expect(plan.run_tests).toBe('true');
      expect(plan.node_matrix).toBe(JSON.stringify(['24']));
      expect(plan.run_node22).toBe('false');
      expect(plan.run_quality).toBe('true');
    });
  });

  it('sets full_suite and run_node22 for the master/release gate', () => {
    withEnv({ CI_FULL_SUITE: 'true' }, () => {
      const plan = planTestBlocks();
      expect(plan.blocks).toEqual(ALL_BLOCKS);
      expect(plan.full_suite).toBe('true');
      expect(plan.node_matrix).toBe(JSON.stringify(['24']));
      expect(plan.run_node22).toBe('true');
      expect(resolveFullSuite()).toBe(true);
    });
  });

  it('disables build for backend-tests-only on devel', () => {
    withEnv({ CI_FULL_SUITE: 'false' }, () => {
      const plan = planTestBlocks({
        fullSuite: false,
        backendTests: true,
        backendSrc: false,
      });
      expect(plan.blocks).toEqual(['backend']);
      expect(plan.run_build).toBe('false');
      expect(plan.run_tests).toBe('true');
      expect(plan.run_backend).toBe('true');
    });
  });
});
