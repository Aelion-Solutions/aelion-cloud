import type { NextConfig } from "next";
import { execSync } from "child_process";
import fs from "fs";
import path from "path";

function normalizeAllowedDevOrigin(value: string): string | null {
  const trimmed = value.trim();
  if (!trimmed) {
    return null;
  }

  const candidate = trimmed.includes("://") ? trimmed : `https://${trimmed}`;

  try {
    return new URL(candidate).hostname;
  } catch {
    return null;
  }
}

function collectAllowedDevOrigins(): string[] {
  const origins = new Set<string>(["localhost", "127.0.0.1"]);
  const values = [process.env.LOCAL_DEV_DOMAIN, process.env.PANEL_UI_URL, process.env.FRONTEND_URL];

  for (const value of values) {
    if (!value) {
      continue;
    }

    for (const entry of value.split(",")) {
      const origin = normalizeAllowedDevOrigin(entry);
      if (origin) {
        origins.add(origin);
      }
    }
  }

  return Array.from(origins);
}

function loadEnvFile(filePath: string, override = false) {
  if (!fs.existsSync(filePath)) {
    return;
  }

  const contents = fs.readFileSync(filePath, "utf8");

  for (const line of contents.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith("#")) {
      continue;
    }

    const separatorIndex = trimmed.indexOf("=");
    if (separatorIndex === -1) {
      continue;
    }

    const key = trimmed.slice(0, separatorIndex).trim();
    if (!key || (!override && process.env[key] !== undefined)) {
      continue;
    }

    let value = trimmed.slice(separatorIndex + 1).trim();
    if (
      (value.startsWith('"') && value.endsWith('"')) ||
      (value.startsWith("'") && value.endsWith("'"))
    ) {
      value = value.slice(1, -1);
    }

    process.env[key] = value;
  }
}

loadEnvFile(path.resolve(__dirname, "../.env"));
loadEnvFile(path.resolve(__dirname, ".env"), true);
loadEnvFile(path.resolve(__dirname, ".env.local"), true);

function readGitOutput(command: string): string {
  try {
    // Build-time only; callers pass fixed git argv strings (not request input).
    return execSync(command, { // nosemgrep: javascript.lang.security.detect-child-process.detect-child-process
      encoding: "utf8",
      cwd: path.resolve(__dirname, ".."),
      stdio: ["ignore", "pipe", "ignore"],
    }).trim();
  } catch {
    return "";
  }
}

function resolveGitSha(): string {
  const fromEnv =
    process.env.NEXT_PUBLIC_GIT_SHA ||
    process.env.GITHUB_SHA ||
    process.env.VERCEL_GIT_COMMIT_SHA ||
    process.env.BUILD_ID;
  if (fromEnv && fromEnv !== "dev") {
    return fromEnv.slice(0, 7);
  }
  const short = readGitOutput("git rev-parse --short HEAD");
  return short || "unknown";
}

function resolveGitBranch(): string {
  const fromEnv =
    process.env.NEXT_PUBLIC_GIT_BRANCH ||
    process.env.GITHUB_REF_NAME ||
    process.env.VERCEL_GIT_COMMIT_REF;
  if (fromEnv) {
    return fromEnv.replace(/^refs\/heads\//, "");
  }
  const branch = readGitOutput("git rev-parse --abbrev-ref HEAD");
  return branch && branch !== "HEAD" ? branch : "unknown";
}

const gitSha = resolveGitSha();
const gitBranch = resolveGitBranch();
const isDev = process.env.NODE_ENV !== "production";

const nextConfig: NextConfig = {
  ...(isDev ? {} : { output: "export" as const, trailingSlash: true }),

  images: {
    unoptimized: true,
  },

  env: {
    NEXT_PUBLIC_GIT_SHA: gitSha,
    NEXT_PUBLIC_GIT_BRANCH: gitBranch,
  },

  allowedDevOrigins: collectAllowedDevOrigins(),

  turbopack: {
    root: path.resolve(__dirname, ".."),
  },
  
  compiler: {
    removeConsole: process.env.NODE_ENV === 'production' ? {
      exclude: ['error', 'warn'],
    } : false,
  },
  
  webpack: (config, { dev }) => {
    if (!dev) {
      config.optimization = {
        ...config.optimization,
        minimize: true,
      };
    }
    return config;
  },
};

if (isDev) {
  nextConfig.rewrites = async () => {
    const backendOrigin = (process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080').replace(/\/$/, '');
    return [
      {
        source: '/api/:path*',
        destination: `${backendOrigin}/api/:path*`,
      },
      {
        source: '/rpc/:path*',
        destination: `${backendOrigin}/rpc/:path*`,
      },
    ];
  };

  nextConfig.headers = async () => {
    return [
      {
        source: '/:path*',
        headers: [
          {
            key: 'X-Frame-Options',
            value: 'DENY',
          },
          {
            key: 'X-Content-Type-Options',
            value: 'nosniff',
          },
          {
            key: 'X-XSS-Protection',
            value: '1; mode=block',
          },
          {
            key: 'Referrer-Policy',
            value: 'strict-origin-when-cross-origin',
          },
          {
            key: 'Permissions-Policy',
            value: 'camera=(), microphone=(), geolocation=(), interest-cohort=()',
          },
          {
            key: 'X-Robots-Tag',
            value: 'noindex, nofollow, noarchive, nosnippet',
          },
        ],
      },
    ];
  };
}

export default nextConfig;
