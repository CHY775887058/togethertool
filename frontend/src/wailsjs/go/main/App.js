// Wails binding stubs - must match Go App method signatures

export function IsReady() {
  return window['go']['main']['App']['IsReady']();
}

export function GetNetworkStatus() {
  return window['go']['main']['App']['GetNetworkStatus']();
}

export function GenerateConnectionCard() {
  return window['go']['main']['App']['GenerateConnectionCard']();
}

export function ConnectByCard(card) {
  return window['go']['main']['App']['ConnectByCard'](card);
}

export function SelectFiles() {
  return window['go']['main']['App']['SelectFiles']();
}

export function SelectFolder() {
  return window['go']['main']['App']['SelectFolder']();
}

export function AddShare(sessID, filePaths) {
  return window['go']['main']['App']['AddShare'](sessID, filePaths);
}

export function RemoveShare(sessID, itemIDs) {
  return window['go']['main']['App']['RemoveShare'](sessID, itemIDs);
}

export function GetShareList(sessID) {
  return window['go']['main']['App']['GetShareList'](sessID);
}

export function RequestDownload(sessID, itemIDs) {
  return window['go']['main']['App']['RequestDownload'](sessID, itemIDs);
}

export function SendFiles(filePaths) {
  return window['go']['main']['App']['SendFiles'](filePaths);
}

export function AcceptTransfer(transferID, fileIndices, downloadDir) {
  return window['go']['main']['App']['AcceptTransfer'](transferID, fileIndices, downloadDir);
}

export function RejectTransfer(transferID) {
  return window['go']['main']['App']['RejectTransfer'](transferID);
}

export function CancelShare() {
  return window['go']['main']['App']['CancelShare']();
}

export function RequestReverseShare() {
  return window['go']['main']['App']['RequestReverseShare']();
}

export function AcceptReverseShare() {
  return window['go']['main']['App']['AcceptReverseShare']();
}

export function RejectReverseShare() {
  return window['go']['main']['App']['RejectReverseShare']();
}

export function StartSpeedTest() {
  return window['go']['main']['App']['StartSpeedTest']();
}

export function GetDisconnectedPeers() {
  return window['go']['main']['App']['GetDisconnectedPeers']();
}

export function Reconnect(sessionID) {
  return window['go']['main']['App']['Reconnect'](sessionID);
}

export function GetConfig() {
  return window['go']['main']['App']['GetConfig']();
}

export function SaveConfig(deviceName, listenPort, downloadDir) {
  return window['go']['main']['App']['SaveConfig'](deviceName, listenPort, downloadDir);
}
