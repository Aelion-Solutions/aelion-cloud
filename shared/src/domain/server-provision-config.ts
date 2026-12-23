/**
 * Server provision metadata layers: group > template > instance_defaults.
 */

export interface ServerProvisionLayer {
  version?: string;
  software?: string;
  memory?: number;
  maxPlayers?: number;
  disk?: number;
  cores?: number;
  javaPath?: string;
  jvmArgs?: string[];
  serverArgs?: string[];
  environment?: Record<string, string>;
  autoStart?: boolean;
  restartOnCrash?: boolean;
  maxRestarts?: number;
  customJarUrl?: string;
  proxyMode?: boolean;
}

export interface ResolvedServerProvisionConfig extends ServerProvisionLayer {
  version: string;
  software: string;
  memory: number;
  maxPlayers: number;
  javaPath: string;
  jvmArgs: string[];
  serverArgs: string[];
  environment: Record<string, string>;
  autoStart: boolean;
  restartOnCrash: boolean;
  maxRestarts: number;
  /** True when the template has an entry-point JAR (daemon uses bundled jar instead of download). */
  usesTemplateEntryPointJar: boolean;
}

export function isProvisionValueDefined(value: unknown): boolean {
  if (value === undefined || value === null) {
    return false;
  }
  if (typeof value === 'string') {
    return value.trim().length > 0;
  }
  if (Array.isArray(value)) {
    return value.length > 0;
  }
  if (typeof value === 'object') {
    return Object.keys(value as object).length > 0;
  }
  return true;
}

function pickLayerValue<T>(
  key: keyof ServerProvisionLayer,
  group: ServerProvisionLayer,
  template: ServerProvisionLayer,
  instance: ServerProvisionLayer,
): T | undefined {
  const groupValue = group[key];
  if (isProvisionValueDefined(groupValue)) {
    return groupValue as T;
  }
  const templateValue = template[key];
  if (isProvisionValueDefined(templateValue)) {
    return templateValue as T;
  }
  const instanceValue = instance[key];
  if (isProvisionValueDefined(instanceValue)) {
    return instanceValue as T;
  }
  return undefined;
}

/**
 * Merge provision metadata with group > template > instance_defaults precedence.
 */
export function mergeProvisionLayers(
  instance: ServerProvisionLayer,
  template: ServerProvisionLayer,
  group: ServerProvisionLayer,
): ServerProvisionLayer {
  return {
    version: pickLayerValue<string>('version', group, template, instance),
    software: pickLayerValue<string>('software', group, template, instance),
    memory: pickLayerValue<number>('memory', group, template, instance),
    maxPlayers: pickLayerValue<number>('maxPlayers', group, template, instance),
    disk: pickLayerValue<number>('disk', group, template, instance),
    cores: pickLayerValue<number>('cores', group, template, instance),
    javaPath: pickLayerValue<string>('javaPath', group, template, instance),
    jvmArgs: pickLayerValue<string[]>('jvmArgs', group, template, instance),
    serverArgs: pickLayerValue<string[]>('serverArgs', group, template, instance),
    environment: pickLayerValue<Record<string, string>>('environment', group, template, instance),
    autoStart: pickLayerValue<boolean>('autoStart', group, template, instance),
    restartOnCrash: pickLayerValue<boolean>('restartOnCrash', group, template, instance),
    maxRestarts: pickLayerValue<number>('maxRestarts', group, template, instance),
    customJarUrl: pickLayerValue<string>('customJarUrl', group, template, instance),
    proxyMode: pickLayerValue<boolean>('proxyMode', group, template, instance),
  };
}
