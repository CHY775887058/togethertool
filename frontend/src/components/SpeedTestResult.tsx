function SpeedTestResult({ downloadSpeed, uploadSpeed }: {
  downloadSpeed: number; uploadSpeed: number;
}) {
  const fmt = (bps: number) => {
    if (bps === 0) return '0';
    if (bps < 1048576) return `${(bps / 1024).toFixed(0)} KB/s`;
    return `${(bps / 1048576).toFixed(1)} MB/s`;
  };
  const max = Math.max(downloadSpeed, uploadSpeed, 1);

  return (
    <div className="panel p-4 mt-3">
      <div className="field-label mb-3">测速结果</div>
      <div className="space-y-3">
        <div>
          <div className="flex items-center justify-between mb-1">
            <span className="text-xs text-muted">下载</span>
            <span className="font-mono text-xs text-accent">{fmt(downloadSpeed)}</span>
          </div>
          <div className="h-[3px] bg-void/50 rounded-full overflow-hidden">
            <div className="h-full bg-gradient-to-r from-accent/50 to-accent rounded-full transition-all duration-500" style={{ width: `${(downloadSpeed / max) * 100}%` }} />
          </div>
        </div>
        <div>
          <div className="flex items-center justify-between mb-1">
            <span className="text-xs text-muted">上传</span>
            <span className="font-mono text-xs text-mint">{fmt(uploadSpeed)}</span>
          </div>
          <div className="h-[3px] bg-void/50 rounded-full overflow-hidden">
            <div className="h-full bg-gradient-to-r from-mint/50 to-mint rounded-full transition-all duration-500" style={{ width: `${(uploadSpeed / max) * 100}%` }} />
          </div>
        </div>
      </div>
    </div>
  );
}

export default SpeedTestResult;
