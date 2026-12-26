/**
 * Aelion Cloud project globals - authoritative source for panel metadata,
 * version, and daemon compatibility range. Generated outputs:
 *   - shared/src/project.ts
 *   - backend/internal/project/project_gen.go
 *   - spec/gen/project.json
 *
 * Later phases may add proto/OpenAPI emitters alongside this package.
 */
namespace Aelion.Project;

model DaemonVersionRange {
  min: string;
  max: string;
  pinned: string;
}

model Address {
  street: string;
  city: string;
  postalCode: string;
  country: string;
}

model CompanyLegal {
  managingDirector: string;
  registrationCourt: string;
  registrationNumber: string;
  vatId: string;
  address: Address;
  email: string;
  phone: string;
  status: string;
}

model Company {
  name: string;
  shortName: string;
  website: string;
  country: string;
  legal: CompanyLegal;
}

model License {
  type: string;
  fullText: string;
  spdx: string;
  eulaHighlights: string[];
}

model DefaultColors {
  primary: string;
  accent: string;
  success: string;
  warning: string;
  danger: string;
}

model DefaultUi {
  dateFormat: string;
  timeZone: string;
  defaultTheme: string;
  compactMode: boolean;
  showServerPreviews: boolean;
  consoleLineLimit: int32;
  refreshInterval: int32;
}

model DefaultSecurity {
  sessionTimeout: int32;
  refreshTokenDays: int32;
  maxLoginAttempts: int32;
  lockoutDuration: int32;
  requireEmailVerification: boolean;
  allowRegistration: boolean;
  twoFactorEnabled: boolean;
  apiRateLimit: int32;
}

model DefaultServer {
  defaultMemory: int32;
  maxMemory: int32;
  defaultDisk: int32;
}

model ExternalEndpoints {
  bugReport: string;
}

model CreditPerson {
  name: string;
  role: string;
  website: string;
}

model Credits {
  developer: CreditPerson;
  technologies: string[];
}

model ProjectGlobals {
  version: string;
  versionLabel: string;
  supportedDaemonVersions: DaemonVersionRange;
  productName: string;
  productNameShort: string;
  productConsole: string;
  productTagline: string;
  productDescription: string;
  productSlogan: string;
  productTaglineMarketing: string;
  packageName: string;
  company: Company;
  license: License;
  defaultColors: DefaultColors;
  defaultUi: DefaultUi;
  defaultSecurity: DefaultSecurity;
  defaultServer: DefaultServer;
  externalEndpoints: ExternalEndpoints;
  credits: Credits;
}

const globals: ProjectGlobals = #{
  version: "0.8.0-nightly.2", // x-release-please-version
  versionLabel: "Alpha",
  supportedDaemonVersions: #{
    min: "0.5.0",
    max: "0.99.0",
    pinned: "",
  },
  productName: "Aelion Cloud System",
  productNameShort: "Aelion Cloud",
  productConsole: "Aelion Console",
  productTagline: "Cloud Infrastructure Manager",
  productDescription: "A modular Minecraft Cloud Server System with multi-node support",
  productSlogan: "Cloud you can trust.",
  productTaglineMarketing: "Effortless Minecraft hosting, elevated.",
  packageName: "aelion-cloud",
  company: #{
    name: "Variiuz",
    shortName: "Variiuz",
    website: "https://github.com/Aelion-Solutions/aelion-cloud",
    country: "Germany",
    legal: #{
      managingDirector: "",
      registrationCourt: "",
      registrationNumber: "",
      vatId: "",
      address: #{
        street: "",
        city: "",
        postalCode: "",
        country: "Germany",
      },
      email: "",
      phone: "",
      status: "Open Source",
    },
  },
  license: #{
    type: "AGPL-3.0",
    fullText: "GNU Affero General Public License v3.0",
    spdx: "AGPL-3.0-only",
    eulaHighlights: #[
      "Community Edition licensed under GNU AGPL-3.0-only",
      "Free to self-host, inspect, modify, and contribute",
      "Modified network-accessible versions must disclose source under AGPL-3.0",
      "Commercial / hosting licenses available separately from Aelion Solutions",
    ],
  },
  defaultColors: #{
    primary: "#3b82f6",
    accent: "#8b5cf6",
    success: "#22c55e",
    warning: "#f59e0b",
    danger: "#ef4444",
  },
  defaultUi: #{
    dateFormat: "relative",
    timeZone: "UTC",
    defaultTheme: "system",
    compactMode: false,
    showServerPreviews: true,
    consoleLineLimit: 1000,
    refreshInterval: 5000,
  },
  defaultSecurity: #{
    sessionTimeout: 15,
    refreshTokenDays: 7,
    maxLoginAttempts: 5,
    lockoutDuration: 15,
    requireEmailVerification: false,
    allowRegistration: false,
    twoFactorEnabled: false,
    apiRateLimit: 100,
  },
  defaultServer: #{
    defaultMemory: 2048,
    maxMemory: 8192,
    defaultDisk: 10240,
  },
  externalEndpoints: #{
    bugReport: "https://github.com/Aelion-Solutions/aelion-cloud/issues/new",
  },
  credits: #{
    developer: #{
      name: "Variiuz",
      role: "Development",
      website: "https://github.com/Variiuz",
    },
    technologies: #[
      "Next.js",
      "React",
      "TypeScript",
      "TailwindCSS",
      "shadcn/ui",
      "Connect-RPC",
    ],
  },
};
