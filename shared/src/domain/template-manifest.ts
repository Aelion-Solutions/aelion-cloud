/** Plain manifest shapes for backend template deployment (not protobuf Messages). */

export interface TemplateManifestFile {
  path: string;
  size: bigint;
  checksum: string;
  isDirectory?: boolean;
}

export interface BuiltTemplateManifest {
  templateId: string;
  templateName: string;
  version: string;
  files: TemplateManifestFile[];
  totalSize: bigint;
  checksum: string;
  entryPointJar?: string;
  generatedAt: string;
}

/** JSON-serializable manifest cached on daemon nodes (sizes as numbers). */
export interface CachedTemplateFile {
  path: string;
  size: number;
  checksum: string;
  isDirectory?: boolean;
  mimeType?: string;
  uploadedAt?: string;
}

export interface CachedTemplateManifest {
  templateId: string;
  templateName: string;
  version: string;
  files: CachedTemplateFile[];
  totalSize: number;
  checksum: string;
  entryPointJar?: string;
  generatedAt: string;
}
