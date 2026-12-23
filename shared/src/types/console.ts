import type { ConsoleLineType } from '../generated/aelion/cloud/v2/types/console_pb.js';

/** Console line stored in DB / returned by REST (ISO timestamp string). */
export interface StoredConsoleMessage {
  serverId: string;
  timestamp: string;
  type: ConsoleLineType;
  content: string;
}
