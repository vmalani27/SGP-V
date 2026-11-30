'use client';

import { useState } from 'react';
import { usePathname } from 'next/navigation';
import { Copy, Check, X, ChevronDown, ChevronUp, RefreshCw } from 'lucide-react';
import { useAppUpdate } from '@/lib/app-update-context';

export default function AppUpdateNotifier() {
  const pathname = usePathname();
  const { status, hasUpdate, dismissed, checking, pullingLabs, pullError, dismiss, checkNow, pullLabs } =
    useAppUpdate();
  const [copied, setCopied] = useState(false);
  const [showDetails, setShowDetails] = useState(false);

  const isHomeScreen = pathname === '/' || pathname === '/dashboard';
  if (!hasUpdate || dismissed || !isHomeScreen || !status) return null;

  const pendingImages = status.images.filter((img) => img.update_available);
  const updateCmd = status.update_command || 'labops stop && labops update && labops start';
  const labOnly = status.has_lab_updates && !status.requires_app_restart;
  const versionLabel = status.release_version || status.channel;

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(updateCmd);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {}
  };

  return (
    <div className="pointer-events-auto w-[420px] max-w-[calc(100vw-2rem)] rounded-xl border border-white/[0.1] bg-[#111318]/95 p-4 text-xs shadow-2xl text-zinc-200 backdrop-blur-md animate-in fade-in slide-in-from-bottom-2 select-none">
      {/* Header */}
      <div className="flex items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-2">
          <span className="h-2 w-2 shrink-0 rounded-full bg-amber-400" />
          <span className="whitespace-nowrap text-[13px] font-semibold tracking-tight text-white">
            Update available
          </span>
          {versionLabel && (
            <span
              className="truncate font-mono text-[11px] text-zinc-500"
              title={versionLabel}
            >
              · {versionLabel}
            </span>
          )}
        </div>
        <button
          type="button"
          onClick={dismiss}
          className="shrink-0 rounded-md p-1 text-zinc-500 transition-colors hover:bg-white/[0.06] hover:text-zinc-200 cursor-pointer"
          aria-label="Dismiss update notification"
        >
          <X className="h-3.5 w-3.5" />
        </button>
      </div>

      {/* Summary */}
      <p className="mt-1.5 text-xs text-zinc-400">
        {labOnly
          ? `${pendingImages.length} lab image${pendingImages.length === 1 ? ' is' : 's are'} behind upstream.`
          : `${pendingImages.length} container image${pendingImages.length === 1 ? ' has' : 's have'} an upstream update.`}
      </p>

      {/* Command bar */}
      <div className="mt-3 flex items-center justify-between gap-2 rounded-lg border border-white/[0.07] bg-[#090a0f] px-3 py-2">
        <code className="overflow-x-auto whitespace-nowrap font-mono text-[11px] text-zinc-200 select-all">
          {updateCmd}
        </code>
        <button
          type="button"
          onClick={handleCopy}
          className="flex shrink-0 items-center gap-1 rounded px-1.5 py-0.5 text-[11px] font-medium text-zinc-400 transition-colors hover:bg-white/[0.06] hover:text-white cursor-pointer"
          title="Copy update command"
        >
          {copied ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
          <span>{copied ? 'Copied' : 'Copy'}</span>
        </button>
      </div>

      {pullError && (
        <p className="mt-2 text-[11px] text-rose-400">{pullError}</p>
      )}

      {/* Expandable image list */}
      {showDetails && pendingImages.length > 0 && (
        <div className="mt-2.5 max-h-32 space-y-1.5 overflow-y-auto rounded-lg border border-white/[0.06] bg-[#090a0f]/70 px-3 py-2">
          {pendingImages.map((img) => (
            <div key={img.key} className="flex items-center justify-between gap-3 text-[11px]">
              <span className="truncate text-zinc-300">{img.name}</span>
              <span className="shrink-0 font-mono text-[10px] text-amber-400/90">
                {img.status}
              </span>
            </div>
          ))}
        </div>
      )}

      {/* Footer actions */}
      <div className="mt-3 flex items-center justify-between gap-2">
        <button
          type="button"
          onClick={() => setShowDetails((v) => !v)}
          className="flex items-center gap-1 text-[11px] text-zinc-500 transition-colors hover:text-zinc-300 cursor-pointer"
        >
          {showDetails ? <ChevronUp className="h-3 w-3" /> : <ChevronDown className="h-3 w-3" />}
          <span>
            {showDetails
              ? 'Hide details'
              : `${pendingImages.length} image${pendingImages.length === 1 ? '' : 's'}`}
          </span>
        </button>

        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={checkNow}
            disabled={checking || pullingLabs}
            className="flex items-center gap-1.5 rounded-md border border-white/[0.08] bg-white/[0.03] px-2.5 py-1 text-[11px] font-medium text-zinc-300 transition-colors hover:bg-white/[0.07] hover:text-white disabled:opacity-50 cursor-pointer"
          >
            <RefreshCw className={`h-3 w-3 ${checking ? 'animate-spin' : ''}`} />
            <span>{checking ? 'Checking' : 'Re-check'}</span>
          </button>
          {labOnly && (
            <button
              type="button"
              onClick={pullLabs}
              disabled={pullingLabs || checking}
              className="rounded-md bg-white px-2.5 py-1 text-[11px] font-medium text-zinc-950 transition-colors hover:bg-zinc-200 disabled:opacity-50 cursor-pointer"
            >
              {pullingLabs ? 'Updating...' : 'Update labs'}
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
