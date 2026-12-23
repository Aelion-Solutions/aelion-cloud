import "@typespec/protobuf";
import "../lib/aelion.tsp";

using TypeSpec.Protobuf;
using Aelion;

@package({ name: "aelion.cloud.v2" })
namespace File {
model FileEntry {
  @field(1)
  name: string;
  @field(2)
  path: string;
  @field(3)
  "type": string;
  @field(4)
  size: int64;
  @field(5)
  modified: Protobuf.WellKnown.Timestamp;
  @field(6)
  permissions?: string;
}
model FileContent {
  @field(1)
  path: string;
  @field(2)
  content: string;
  @field(3)
  encoding: string;
}
model ListFilesRequest {
  @field(1)
  server_id: string;
  @field(2)
  path: string;
}
model ListFilesResponse {
  @field(1)
  entries: FileEntry[];
}
model ReadFileRequest {
  @field(1)
  server_id: string;
  @field(2)
  path: string;
}
model WriteFileRequest {
  @field(1)
  server_id: string;
  @field(2)
  path: string;
  @field(3)
  content: string;
  @field(4)
  encoding?: string;
}
model DeleteFileRequest {
  @field(1)
  server_id: string;
  @field(2)
  path: string;
}
model CreateDirectoryRequest {
  @field(1)
  server_id: string;
  @field(2)
  path: string;
}
model MoveFileRequest {
  @field(1)
  server_id: string;
  @field(2)
  source: string;
  @field(3)
  destination: string;
}
model CopyFileRequest {
  @field(1)
  server_id: string;
  @field(2)
  source: string;
  @field(3)
  destination: string;
}
model WriteFileChunkRequest {
  @field(1)
  server_id: string;
  @field(2)
  path: string;
  @field(3)
  offset: int64;
  @field(4)
  content: string;
  @field(5)
  encoding?: string;
  @field(6)
  final?: boolean;
}
model ReadFileChunkRequest {
  @field(1)
  server_id: string;
  @field(2)
  path: string;
  @field(3)
  offset: int64;
  @field(4)
  length: int64;
}
model ReadFileChunkResponse {
  @field(1)
  path: string;
  @field(2)
  content: string;
  @field(3)
  encoding: string;
  @field(4)
  offset: int64;
  @field(5)
  length: int64;
  @field(6)
  total_size: int64;
  @field(7)
  eof: boolean;
}
model CompressFilesRequest {
  @field(1)
  server_id: string;
  @field(2)
  paths: string[];
}
model CompressFilesResponse {
  @field(1)
  content: string;
  @field(2)
  encoding: string;
  @field(3)
  filename: string;
}
model ExtractZipRequest {
  @field(1)
  server_id: string;
  @field(2)
  target_path: string;
  @field(3)
  content?: string;
  @field(4)
  encoding?: string;
  @field(5)
  source_path?: string;
  @field(6)
  clear_existing?: boolean;
}
model SftpJail {
  @field(1)
  server_id: string;
  @field(2)
  folder: string;
  @field(3)
  writable: boolean;
}
model UpsertSftpAccountRequest {
  @field(1)
  username: string;
  @field(2)
  password_hash: string;
  /** Deprecated: jail list is authoritative. Kept for proto field stability. */
  @field(3)
  server_id: string;
  @field(4)
  enabled: boolean;
  @field(5)
  jails: SftpJail[];
}
model RevokeSftpAccountRequest {
  @field(1)
  username: string;
  @field(2)
  server_id?: string;
}
model SyncSftpAccountsRequest {
  @field(1)
  accounts: UpsertSftpAccountRequest[];
}
model SftpLoginEvent {
  @field(1)
  username: string;
}
}
