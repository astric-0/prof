import React, { useState } from 'react';
import type { Prof } from '../types';
import { Send, Square } from 'lucide-react';

interface ComposerProps {
  profs: Prof[];
  selectedProfId: string; // 'auto' or prof.id
  onChangeProf: (id: string) => void;
  onSend: (prompt: string, mode: string) => void;
  onStop: () => void;
  busy: boolean;
  lastStats?: string;
}

const MODES = ['ELI5', 'Deeper', 'Diagram it', 'Example', 'Cheat sheet', 'Lab', 'Quiz'];

export const Composer: React.FC<ComposerProps> = ({
  profs,
  selectedProfId,
  onChangeProf,
  onSend,
  onStop,
  busy,
  lastStats,
}) => {
  const [text, setText] = useState('');
  const [activeMode, setActiveMode] = useState('');

  const handleSubmit = () => {
    const trimmed = text.trim();
    if (!trimmed && !activeMode) return;
    if (busy) return;
    onSend(trimmed, activeMode);
    setText('');
    setActiveMode('');
  };

  return (
    <div className="border-t px-3 py-2.5 space-y-2" style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}>
      <div className="tab-strip flex items-center gap-1.5 overflow-x-auto pb-0.5">
        <select
          value={selectedProfId}
          onChange={(e) => onChangeProf(e.target.value)}
          className="text-[11px] font-medium px-2 py-0.5 rounded-full border outline-none shrink-0"
          style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          title="Select Prof persona (Auto picks Dev vs Phil by subject)"
        >
          <option value="auto">Auto Prof</option>
          {profs.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>

        {MODES.map((m) => {
          const isOn = activeMode === m;
          return (
            <button
              key={m}
              type="button"
              onClick={() => setActiveMode(isOn ? '' : m)}
              className="text-[11px] px-2 py-0.5 rounded-full border shrink-0 transition"
              style={{
                background: isOn ? '#d97706' : 'var(--bg-card)',
                color: isOn ? '#ffffff' : 'var(--text-main)',
                borderColor: isOn ? '#d97706' : 'var(--border-main)',
              }}
            >
              {m}
            </button>
          );
        })}
      </div>

      <div
        className="flex items-end gap-2 rounded-xl border px-3 py-2"
        style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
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
            activeMode === 'Quiz'
              ? 'Press Enter to start 3-question session quiz, or specify a topic...'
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
            style={{ background: '#d97706' }}
            aria-label="Send"
          >
            <Send size={14} />
          </button>
        )}
      </div>

      <div className="flex items-center justify-between text-[10px]" style={{ color: 'var(--text-muted)' }}>
        <span className="flex items-center gap-1.5">
          <span className={`w-1.5 h-1.5 rounded-full ${busy ? 'bg-amber-500 animate-pulse' : 'bg-emerald-500'}`} />
          {busy ? 'Prof is thinking...' : 'Ready — ask away'}
        </span>
        {lastStats && <span>{lastStats}</span>}
      </div>
    </div>
  );
};
