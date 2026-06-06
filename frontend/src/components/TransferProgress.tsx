function TransferProgress({ fileName, progress, speed, remaining }: {
  fileName: string; progress: number; speed: string; remaining: string;
}) {
  return (
    <div className="py-1.5">
      <div className="flex items-center justify-between mb-1">
        <span className="font-mono text-xs text-muted truncate">{fileName}</span>
        <span className="font-mono text-xs text-accent/40">{Math.round(progress)}%</span>
      </div>
      <div className="progress-track">
        <div className="progress-fill" style={{ width: `${Math.min(progress, 100)}%` }} />
      </div>
      <div className="flex items-center justify-between mt-0.5">
        <span className="font-mono text-xs text-subtle">{speed}</span>
        <span className="font-mono text-xs text-subtle">{remaining}</span>
      </div>
    </div>
  );
}

export default TransferProgress;
