// Wails binding type declarations - must match Go App method signatures

export function IsReady(): Promise<boolean>;
export function GetNetworkStatus(): Promise<NetworkStatus>;
export function GenerateConnectionCard(): Promise<string>;
export function ConnectByCard(card: string): Promise<void>;
export function SelectFiles(): Promise<string[]>;
export function SelectFolder(): Promise<string>;
export function AddShare(sessID: string, filePaths: string[]): Promise<SharedItem[]>;
export function RemoveShare(sessID: string, itemIDs: string[]): Promise<void>;
export function GetShareList(sessID: string): Promise<SharedItem[]>;
export function RequestDownload(sessID: string, itemIDs: string[]): Promise<void>;
export function SendFiles(filePaths: string[]): Promise<void>;
export function AcceptTransfer(transferID: string, fileIndices: number[], downloadDir: string): Promise<void>;
export function RejectTransfer(transferID: string): Promise<void>;
export function CancelShare(): Promise<void>;
export function RequestReverseShare(): Promise<void>;
export function AcceptReverseShare(): Promise<void>;
export function RejectReverseShare(): Promise<void>;
export function StartSpeedTest(): Promise<void>;
export function GetDisconnectedPeers(): Promise<DisconnectedPeer[]>;
export function Reconnect(sessionID: string): Promise<void>;
export function GetConfig(): Promise<Config>;
export function SaveConfig(deviceName: string, listenPort: number, downloadDir: string): Promise<void>;

interface NetworkStatus {
  status: string;
  device_name: string;
  listen_port: number;
  lan_addrs: string[];
  public_addr: string;
  nat_type: string;
  upnp_port?: number;
}

interface SharedItem {
  id: string;
  name: string;
  size: number;
  is_dir: boolean;
  file_count: number;
  path: string;
  files?: FileEntry[];
}

interface FileEntry {
  index: number;
  relative_path: string;
  size: number;
  is_dir: boolean;
}

interface Config {
  device_name: string;
  listen_port: number;
  download_dir: string;
}

interface DisconnectedPeer {
  session_id: string;
  device_name: string;
  card_str: string;
}
