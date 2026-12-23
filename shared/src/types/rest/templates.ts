/** Plain JSON bodies for template REST endpoints (not protobuf Messages). */

export interface RestTemplateConfig {
  memory: number;
  maxPlayers?: number;
  javaVersion?: string;
  jvmArgs?: string[];
  serverArgs?: string[];
  startCommand?: string;
  environment?: Record<string, string>;
}

export interface RestCreateTemplateRequest {
  name: string;
  description?: string;
  serverSoftware?: string;
  minecraftVersion?: string;
  category?: string;
  type?: string;
  version?: string;
  allowedNodeIds?: string[];
  defaultConfig: RestTemplateConfig;
}

export interface RestUpdateTemplateRequest {
  name?: string;
  description?: string;
  serverSoftware?: string;
  minecraftVersion?: string;
  category?: string;
  type?: string;
  version?: string;
  allowedNodeIds?: string[];
  defaultConfig?: RestTemplateConfig;
}
