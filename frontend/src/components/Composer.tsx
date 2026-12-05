import React, { useEffect, useState } from 'react';
import type { Prof } from '../types';
import { Bot, Clipboard, GitBranch, Send, Square } from 'lucide-react';

interface ComposerProps {
  profs: Prof[];
  selectedProfId: string; // 'auto' or prof.id
  canAside: boolean;
  onChangeProf: (id: string) => void;
  onSend: (prompt: string, mode: string) => void;
  onSide: (prompt: string) => void;
  onExplainClipboard: () => Promise<string>;
  onStop: () => void;
  busy: boolean;
  engineMode?: string;
  agentId?: string;
  agentName?: string;
  lastStats?: string;
}

/** Minimal 12x12 icon representing the active ACP backend. */
const AcpIcon: React.FC<{ agentId?: string }> = ({ agentId }) => {
  const id = (agentId || '').toLowerCase();
  if (id === 'agy' || id.includes('antigravity')) {
    return (
      <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d="M12 2L14.8 9.2L22 12L14.8 14.8L12 22L9.2 14.8L2 12L9.2 9.2Z" />
        <circle cx="12" cy="12" r="2" fill="currentColor" />
      </svg>
    );
  }
  if (id.includes('claude')) {
    return (
      <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" aria-hidden="true">
        <path d="M12 3v18M3 12h18M5.6 5.6l12.8 12.8M18.4 5.6L5.6 18.4" />
      </svg>
    );
  }
  if (id.includes('copilot')) {
    return (
      <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d="M4 13a8 8 0 0 1 16 0v3a2 2 0 0 1-2 2h-2l-1-3h-6l-1 3H6a2 2 0 0 1-2-2v-3Z" />
        <path d="M9 11v2M15 11v2" />
      </svg>
    );
  }
  if (id.includes('gemini')) {
    return (
      <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinejoin="round" aria-hidden="true">
        <path d="M12 2C12 7.5 16.5 12 22 12C16.5 12 12 16.5 12 22C12 16.5 7.5 12 2 12C7.5 12 12 7.5 12 2Z" />
      </svg>
    );
  }
  return <Bot size={12} aria-hidden="true" />;
};

function modesForProf(profId: string): string[] {
  const practiceMode =
    profId === 'phil' ? 'Thought Exp.' : profId === 'ric' ? 'Reflect' : 'Lab';
  return ['ELI5', 'Deeper', 'Diagram it', 'Example', 'Cheat sheet', practiceMode, 'Quiz'];
}

export const Composer: React.FC<ComposerProps> = ({
  profs,
  selectedProfId,
  canAside,
  onChangeProf,
  onSend,
  onSide,
  onExplainClipboard,
  onStop,
  busy,
  engineMode,
  agentId,
  agentName,
  lastStats,
}) => {
  const [text, setText] = useState('');
  const [activeMode, setActiveMode] = useState('');
  const [asideMode, setAsideMode] = useState(false);

  const modes = modesForProf(selectedProfId);
  const selectedProf = profs.find((p) => p.id === selectedProfId);
  const accentColor = selectedProf?.accent || '#d97706';

  useEffect(() => {
    if (activeMode && !modes.includes(activeMode)) {
      setActiveMode('');
    }
  }, [activeMode, modes]);

  const handleSubmit = () => {
    const trimmed = text.trim();
    if (!trimmed && !activeMode) return;
    if (busy) return;
    if (asideMode && canAside && trimmed) {
      onSide(trimmed);
      setAsideMode(false);
    } else {
      onSend(trimmed, activeMode);
    }
    setText('');
    setActiveMode('');
  };

  const handleClipboard = async () => {
    if (busy) return;
    const clip = await onExplainClipboard();
    if (clip.trim()) {
      setText(`Explain this:\n\n\`\`\`\n${clip.trim()}\n\`\`\``);
    }
  };

  return (
    <div className="border-t px-3 py-2.5 space-y-2" style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}>
      <div className="tab-strip flex items-center gap-1.5 overflow-x-auto pb-0.5">
        <select
          value={selectedProfId}
          onChange={(e) => onChangeProf(e.target.value)}
          className="text-[11px] font-medium px-2 py-0.5 rounded-full border outline-none shrink-0"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          title="Select Prof persona (Auto picks Dev, Phil, or Ric by subject)"
        >
          <option value="auto">Auto Prof</option>
          {profs.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>

        {canAside && (
          <button
            type="button"
            onClick={() => setAsideMode((a) => !a)}
            className="text-[11px] px-2 py-0.5 rounded-full border shrink-0 transition flex items-center gap-1"
            style={{
              background: asideMode ? '#7c3aed' : 'var(--bg-card)',
              color: asideMode ? '#ffffff' : 'var(--text-main)',
              borderColor: asideMode ? '#7c3aed' : 'var(--border-main)',
            }}
            title="Ask aside in a new forked tab without losing this thread"
          >
            <GitBranch size={10} /> Aside
          </button>
        )}

        <button
          type="button"
          onClick={handleClipboard}
          className="text-[11px] px-2 py-0.5 rounded-full border shrink-0 transition flex items-center gap-1 hover:opacity-85"
          style={{
            background: 'var(--bg-card)',
            color: 'var(--text-main)',
            borderColor: 'var(--border-main)',
          }}
          title="Paste clipboard text to explain"
        >
          <Clipboard size={10} /> Clip
        </button>

        {modes.map((m) => {
          const isOn = activeMode === m;
          return (
            <button
              key={m}
              type="button"
              onClick={() => {
                setAsideMode(false);
                setActiveMode(isOn ? '' : m);
              }}
              className="text-[11px] px-2 py-0.5 rounded-full border shrink-0 transition"
              style={{
                background: isOn ? accentColor : 'var(--bg-card)',
                color: isOn ? '#ffffff' : 'var(--text-main)',
                borderColor: isOn ? accentColor : 'var(--border-main)',
              }}
            >
              {m}
            </button>
          );
        })}
      </div>

      <div
        className="flex items-end gap-2 rounded-xl border px-3 py-2"
        style={{ background: 'var(--bg-card)', borderColor: asideMode ? '#7c3aed' : 'var(--border-main)' }}
      >
        <textarea
          rows={1}
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.shiftKey) {
              e.preventDefault();
              handleSubmit();
            }
          }}
          placeholder={
            asideMode
              ? 'Ask an aside in a new forked tab...'
              : activeMode === 'Quiz'
                ? 'Press Enter to start 3-question session quiz, or specify a topic...'
                : activeMode === 'Reflect'
                  ? 'Paste lyrics or share why this song resonates with you...'
                  : selectedProfId === 'ric'
                    ? 'Ask Ric about lyrics, metaphors, or meaning... (Enter to send)'
                    : 'Ask Prof anything... (Enter to send)'
          }
          className="flex-1 bg-transparent outline-none resize-none text-sm max-h-28"
          disabled={busy}
        />
        {busy ? (
          <button
            type="button"
            onClick={onStop}
            className="p-2 rounded-lg text-white hover:opacity-90 transition shrink-0"
            style={{ background: '#dc2626' }}
            title="Stop thinking"
            aria-label="Stop"
          >
            <Square size={14} fill="currentColor" />
          </button>
        ) : (
          <button
            type="button"
            onClick={handleSubmit}
            disabled={!text.trim() && !activeMode}
            className="p-2 rounded-lg text-white disabled:opacity-40 transition shrink-0"
            style={{ background: asideMode ? '#7c3aed' : accentColor }}
            aria-label="Send"
          >
            <Send size={14} />
          </button>
        )}
      </div>

      <div className="flex items-center justify-between text-[10px]" style={{ color: 'var(--text-muted)' }}>
        <span className="flex items-center gap-1.5">
          <span className={`w-1.5 h-1.5 rounded-full ${busy ? 'bg-amber-500 animate-pulse' : 'bg-emerald-500'}`} />
          {busy ? 'Prof is streaming...' : asideMode ? 'Aside mode — opens a forked tab' : 'Ready — ask away'}
          {engineMode === 'one-shot' ? (
            <span className="px-1 rounded text-[9px]" style={{ color: '#f59e0b', background: 'rgba(217,119,6,0.14)' }}>
              ⚠ one-shot (guard off)
            </span>
          ) : engineMode === 'acp' ? (
            <span
              className="inline-flex items-center opacity-75 hover:opacity-100 transition-opacity cursor-default"
              title={agentName ? `${agentName} (ACP)` : 'ACP'}
              aria-label={agentName ? `${agentName} (ACP)` : 'ACP'}
            >
              <AcpIcon agentId={agentId} />
            </span>
          ) : null}
        </span>
        {lastStats && <span>{lastStats}</span>}
      </div>
    </div>
  );
};
