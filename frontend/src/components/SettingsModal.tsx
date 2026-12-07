import React, { useEffect, useState } from 'react';
import { api } from '../api';
import { EventsOn } from '../../wailsjs/runtime/runtime';
import type { AgentInfo, ModelInfo, Prof, Settings, ThemeMode } from '../types';
import {
  Bot,
  Command,
  Cpu,
  Eye,
  FolderOpen,
  Ghost,
  Palette,
  RefreshCw,
  Sliders,
  Sparkles,
  UserCog,
  X,
} from 'lucide-react';

interface SettingsModalProps {
  settings: Settings;
  agents: AgentInfo[];
  models: ModelInfo[];
  profs: Prof[];
  loadingModels: boolean;
  onRefreshModels: () => void;
  onChange: (next: Settings) => void;
  onDockNow: (side: 'left' | 'right') => void;
  onOpenProfsFile: () => void;
  onOpenAgentsFile: () => void;
  onOpenLessonsFolder: () => void;
  onPickLessonsDir: () => void;
  onRestartBackend: () => void;
  onClose: () => void;
}

const THEMES: { id: ThemeMode; label: string; swatch: string; ring: string }[] = [
  { id: 'light', label: 'Warm Light', swatch: '#f7f4ee', ring: '#d97706' },
  { id: 'dark', label: 'Slate Dark', swatch: '#0f172a', ring: '#38bdf8' },
  { id: 'black', label: 'Pure Black', swatch: '#000000', ring: '#a1a1aa' },
];

const EFFORTS = [
  { id: '', label: 'Default' },
  { id: 'low', label: 'Low' },
  { id: 'medium', label: 'Medium' },
  { id: 'high', label: 'High' },
  { id: 'xhigh', label: 'XHigh' },
];

const FONT_SCALES = [
  { value: 0.85, label: 'Compact' },
  { value: 1.0, label: 'Normal' },
  { value: 1.15, label: 'Large' },
];

const LENGTH_LABELS: Record<number, string> = {
  1: 'Terse (2–4 lines)',
  2: 'Brief',
  3: 'Balanced',
  4: 'Detailed',
  5: 'Deep Dive',
};

export const SettingsModal: React.FC<SettingsModalProps> = ({
  settings,
  agents,
  models,
  profs,
  loadingModels,
  onRefreshModels,
  onChange,
  onDockNow,
  onOpenProfsFile,
  onOpenAgentsFile,
  onOpenLessonsFolder,
  onPickLessonsDir,
  onRestartBackend,
  onClose,
}) => {
  const [customModel, setCustomModel] = useState(
    models.some((m) => m.id === settings.model) ? '' : settings.model,
  );
  const [recordingField, setRecordingField] = useState<'hotkey' | 'launchHotkey' | null>(null);
  const [hotkeyHint, setHotkeyHint] = useState('');
  const [hotkeyStatus, setHotkeyStatus] = useState<{
    hotkey: string;
    active: boolean;
    mode: string;
    error?: string;
  } | null>(null);

  useEffect(() => {
    api.getHotkeyStatus().then(setHotkeyStatus).catch(() => {});
    const off = EventsOn('prof:hotkey-status', (st: any) => {
      if (st) setHotkeyStatus(st);
    });
    return () => off();
  }, []);

  useEffect(() => {
    setCustomModel(models.some((m) => m.id === settings.model) ? '' : settings.model);
  }, [settings.agent, settings.model, models]);

  const activeAgent = agents.find((a) => a.id === settings.agent) || agents[0];

  const patch = (partial: Partial<Settings>) => {
    onChange({ ...settings, ...partial });
  };

  const handleHotkeyKeyDown = (
    field: 'hotkey' | 'launchHotkey',
    e: React.KeyboardEvent<HTMLButtonElement>,
  ) => {
    e.preventDefault();
    e.stopPropagation();

    if (e.key === 'Escape' && !e.ctrlKey && !e.altKey && !e.shiftKey && !e.metaKey) {
      setRecordingField(null);
      setHotkeyHint('');
      return;
    }

    if (['Control', 'Shift', 'Alt', 'Meta'].includes(e.key)) {
      return;
    }

    const mods: string[] = [];
    if (e.ctrlKey) mods.push('Ctrl');
    if (e.shiftKey) mods.push('Shift');
    if (e.altKey) mods.push('Alt');
    if (e.metaKey) mods.push('Win');

    if (mods.length === 0) {
      setHotkeyHint('Include at least one modifier (Ctrl, Shift, Alt, or Win).');
      return;
    }
    if (field === 'launchHotkey' && e.metaKey) {
      setHotkeyHint('Cold-launch Start Menu shortcut cannot use the Win key.');
      return;
    }

    let mainKey = '';
    if (/^Key[A-Z]$/.test(e.code)) {
      mainKey = e.code.slice(3);
    } else if (/^Digit[0-9]$/.test(e.code)) {
      mainKey = e.code.slice(5);
    } else if (/^F([1-9]|1[0-9]|2[0-4])$/.test(e.key.toUpperCase())) {
      mainKey = e.key.toUpperCase();
    } else if (e.code === 'Space' || e.key === ' ') {
      mainKey = 'Space';
    } else if (e.key.startsWith('Arrow')) {
      mainKey = e.key.slice(5);
    } else if (['Tab', 'Enter', 'Backspace', 'Insert', 'Delete', 'Home', 'End', 'PageUp', 'PageDown'].includes(e.key)) {
      mainKey = e.key;
    } else if (e.key.length === 1 && /^[a-z0-9`\-=[\]\\;',./]$/i.test(e.key)) {
      mainKey = e.key.toUpperCase();
    }

    if (!mainKey) {
      setHotkeyHint(`Unsupported key "${e.key}". Try A–Z, 0–9, F1–F24, or Space.`);
      return;
    }

    const combo = [...mods, mainKey].join('+');
    const other = field === 'hotkey' ? settings.launchHotkey : settings.hotkey;
    if (other && combo.toLowerCase() === other.toLowerCase()) {
      setHotkeyHint('Focus hotkey and Cold-launch hotkey must be different.');
      return;
    }

    setHotkeyHint('');
    setRecordingField(null);
    patch({ [field]: combo });
  };

  const handleAgentChange = (nextAgentId: string) => {
    const nextModelMap = {
      ...(settings.agentModels || {}),
      [settings.agent]: settings.model,
    };
    const nextModel = nextModelMap[nextAgentId] || '';
    setCustomModel('');
    patch({
      agent: nextAgentId,
      model: nextModel,
      agentModels: nextModelMap,
    });
  };

  const ToggleRow: React.FC<{
    label: string;
    hint?: string;
    checked: boolean;
    onToggle: (v: boolean) => void;
  }> = ({ label, hint, checked, onToggle }) => (
    <label className="flex items-center justify-between gap-3 py-1.5 cursor-pointer">
      <div className="min-w-0">
        <div className="text-xs font-medium">{label}</div>
        {hint && (
          <div className="text-[10px] leading-snug" style={{ color: 'var(--text-muted)' }}>
            {hint}
          </div>
        )}
      </div>
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        onClick={() => onToggle(!checked)}
        className="w-9 h-5 rounded-full relative transition-colors shrink-0 border"
        style={{
          background: checked ? 'var(--accent)' : 'var(--bg-muted)',
          borderColor: checked ? 'var(--accent)' : 'var(--border-main)',
        }}
      >
        <span
          className="block w-3.5 h-3.5 rounded-full bg-white transition-transform absolute top-[2px]"
          style={{ transform: checked ? 'translateX(17px)' : 'translateX(2px)' }}
        />
      </button>
    </label>
  );

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/65 backdrop-blur-[2px] p-3"
      onClick={onClose}
    >
      <div
        className="w-full max-w-md max-h-[88vh] rounded-xl border shadow-2xl flex flex-col overflow-hidden"
        style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--border-main)' }}
        onClick={(e) => e.stopPropagation()}
      >
        {/* Modal Header */}
        <div
          className="flex items-center justify-between px-4 py-2.5 border-b shrink-0"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-card)' }}
        >
          <div className="flex items-center gap-2 font-semibold text-xs">
            <Sliders size={14} style={{ color: 'var(--accent)' }} />
            <span>Prof Settings</span>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="p-1 rounded-md hover:opacity-75"
            aria-label="Close settings"
          >
            <X size={15} />
          </button>
        </div>

        {/* Scrollable Body */}
        <div className="flex-1 overflow-y-auto p-4 space-y-4">
          {/* Theme */}
          <section
            className="rounded-lg border p-3 space-y-2.5"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
              <Palette size={12} /> Appearance &amp; Theme
            </div>
            <div className="grid grid-cols-3 gap-2">
              {THEMES.map((t) => {
                const active = settings.theme === t.id;
                return (
                  <button
                    key={t.id}
                    type="button"
                    onClick={() => patch({ theme: t.id })}
                    className="flex flex-col items-center gap-1.5 p-2 rounded-lg border text-[11px] font-medium transition"
                    style={{
                      borderColor: active ? 'var(--accent)' : 'var(--border-main)',
                      background: active ? 'var(--bg-muted)' : 'transparent',
                    }}
                  >
                    <span
                      className="w-6 h-6 rounded-full border"
                      style={{
                        background: t.swatch,
                        borderColor: active ? t.ring : 'var(--border-main)',
                      }}
                    />
                    <span>{t.label}</span>
                  </button>
                );
              })}
            </div>

            <div className="pt-1 flex items-center justify-between gap-2">
              <span className="text-xs font-medium">Text size</span>
              <div className="flex gap-1">
                {FONT_SCALES.map((fs) => {
                  const active = Math.abs(settings.fontScale - fs.value) < 0.05;
                  return (
                    <button
                      key={fs.label}
                      type="button"
                      onClick={() => patch({ fontScale: fs.value })}
                      className="px-2 py-0.5 rounded text-[11px] border"
                      style={{
                        background: active ? 'var(--accent)' : 'var(--bg-muted)',
                        color: active ? '#ffffff' : 'var(--text-main)',
                        borderColor: active ? 'var(--accent)' : 'var(--border-main)',
                      }}
                    >
                      {fs.label}
                    </button>
                  );
                })}
              </div>
            </div>
          </section>

          {/* Ghost Mode & Visibility */}
          <section
            className="rounded-lg border p-3 space-y-2.5"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
              <Ghost size={12} /> Ghost Mode &amp; Visibility
            </div>

            <ToggleRow
              label="Ghost Mode"
              hint="Fade window when cursor moves away so it stays unobtrusive"
              checked={settings.ghostMode}
              onToggle={(v) => patch({ ghostMode: v })}
            />

            <ToggleRow
              label="Always on Top"
              hint="Keep Prof floating above editors and browsers"
              checked={settings.alwaysOnTop}
              onToggle={(v) => patch({ alwaysOnTop: v })}
            />

            <div className="pt-1.5 border-t space-y-2.5" style={{ borderColor: 'var(--border-main)' }}>
              <div className="flex items-center justify-between gap-2">
                <div>
                  <div className="text-xs font-medium flex items-center gap-1.5">
                    <Command size={12} /> Focus &amp; Un-fade Hotkey
                  </div>
                  <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                    Instant focus &amp; un-fade when Prof is open (default: Shift+Alt+P)
                  </div>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  <button
                    type="button"
                    onClick={() => {
                      setHotkeyHint('');
                      setRecordingField((v) => (v === 'hotkey' ? null : 'hotkey'));
                    }}
                    onBlur={() => setRecordingField((v) => (v === 'hotkey' ? null : v))}
                    onKeyDown={
                      recordingField === 'hotkey'
                        ? (e) => handleHotkeyKeyDown('hotkey', e)
                        : undefined
                    }
                    className="px-2.5 py-1 rounded text-[11px] font-mono border min-w-[118px] text-center transition"
                    style={{
                      background: recordingField === 'hotkey' ? 'var(--accent)' : 'var(--bg-muted)',
                      color: recordingField === 'hotkey' ? '#ffffff' : 'var(--text-main)',
                      borderColor: recordingField === 'hotkey' ? 'var(--accent)' : 'var(--border-main)',
                    }}
                    title="Click and press your desired key combination"
                  >
                    {recordingField === 'hotkey' ? 'Press keys…' : settings.hotkey || 'Disabled'}
                  </button>
                  {settings.hotkey !== 'Shift+Alt+P' && (
                    <button
                      type="button"
                      onClick={() => {
                        setRecordingField(null);
                        setHotkeyHint('');
                        patch({ hotkey: 'Shift+Alt+P' });
                      }}
                      className="px-2 py-1 rounded text-[10px] border"
                      style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                      title="Reset to Shift+Alt+P"
                    >
                      Reset
                    </button>
                  )}
                  {settings.hotkey && (
                    <button
                      type="button"
                      onClick={() => {
                        setRecordingField(null);
                        setHotkeyHint('');
                        patch({ hotkey: '' });
                      }}
                      className="px-2 py-1 rounded text-[10px] border"
                      style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                      title="Disable focus hotkey"
                    >
                      Clear
                    </button>
                  )}
                </div>
              </div>

              <div className="flex items-center justify-between gap-2">
                <div>
                  <div className="text-xs font-medium flex items-center gap-1.5">
                    <Command size={12} /> Cold-Launch Hotkey
                  </div>
                  <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                    Launches Prof via Start Menu shortcut when closed (default: Ctrl+Alt+P)
                  </div>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  <button
                    type="button"
                    onClick={() => {
                      setHotkeyHint('');
                      setRecordingField((v) => (v === 'launchHotkey' ? null : 'launchHotkey'));
                    }}
                    onBlur={() => setRecordingField((v) => (v === 'launchHotkey' ? null : v))}
                    onKeyDown={
                      recordingField === 'launchHotkey'
                        ? (e) => handleHotkeyKeyDown('launchHotkey', e)
                        : undefined
                    }
                    className="px-2.5 py-1 rounded text-[11px] font-mono border min-w-[118px] text-center transition"
                    style={{
                      background: recordingField === 'launchHotkey' ? 'var(--accent)' : 'var(--bg-muted)',
                      color: recordingField === 'launchHotkey' ? '#ffffff' : 'var(--text-main)',
                      borderColor: recordingField === 'launchHotkey' ? 'var(--accent)' : 'var(--border-main)',
                    }}
                    title="Click and press your desired key combination (Ctrl/Shift/Alt + key)"
                  >
                    {recordingField === 'launchHotkey'
                      ? 'Press keys…'
                      : settings.launchHotkey || 'Disabled'}
                  </button>
                  {settings.launchHotkey !== 'Ctrl+Alt+P' && (
                    <button
                      type="button"
                      onClick={() => {
                        setRecordingField(null);
                        setHotkeyHint('');
                        patch({ launchHotkey: 'Ctrl+Alt+P' });
                      }}
                      className="px-2 py-1 rounded text-[10px] border"
                      style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                      title="Reset to Ctrl+Alt+P"
                    >
                      Reset
                    </button>
                  )}
                  {settings.launchHotkey && (
                    <button
                      type="button"
                      onClick={() => {
                        setRecordingField(null);
                        setHotkeyHint('');
                        patch({ launchHotkey: '' });
                      }}
                      className="px-2 py-1 rounded text-[10px] border"
                      style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                      title="Disable cold-launch hotkey"
                    >
                      Clear
                    </button>
                  )}
                </div>
              </div>

              {hotkeyHint && (
                <div className="text-[10px] text-amber-400">{hotkeyHint}</div>
              )}
              {hotkeyStatus?.mode === 'error' && hotkeyStatus.error && (
                <div className="text-[10px] text-rose-400">{hotkeyStatus.error}</div>
              )}
              {hotkeyStatus?.active && (
                <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                  Focus hotkey active ({hotkeyStatus.hotkey}) — instant focus &amp; un-fade when running.
                </div>
              )}
            </div>

            <div className="space-y-1 pt-1">
              <div className="flex justify-between text-[11px]">
                <span>Idle opacity (cursor off app)</span>
                <span className="font-mono" style={{ color: 'var(--text-muted)' }}>
                  {Math.round(settings.ghostOpacity * 100)}%
                </span>
              </div>
              <input
                type="range"
                min={5}
                max={100}
                step={1}
                value={Math.round(settings.ghostOpacity * 100)}
                onChange={(e) => patch({ ghostOpacity: Number(e.target.value) / 100 })}
                className="w-full prof-slider"
              />
            </div>

            <div className="space-y-1">
              <div className="flex justify-between text-[11px]">
                <span>Active opacity (cursor on app)</span>
                <span className="font-mono" style={{ color: 'var(--text-muted)' }}>
                  {Math.round(settings.activeOpacity * 100)}%
                </span>
              </div>
              <input
                type="range"
                min={40}
                max={100}
                step={1}
                value={Math.round(settings.activeOpacity * 100)}
                onChange={(e) => patch({ activeOpacity: Number(e.target.value) / 100 })}
                className="w-full prof-slider"
              />
            </div>

            <div className="space-y-1">
              <div className="flex justify-between text-[11px]">
                <span>Fade-out delay</span>
                <span className="font-mono" style={{ color: 'var(--text-muted)' }}>
                  {settings.fadeDelayMs} ms
                </span>
              </div>
              <input
                type="range"
                min={0}
                max={2000}
                step={100}
                value={settings.fadeDelayMs}
                onChange={(e) => patch({ fadeDelayMs: Number(e.target.value) })}
                className="w-full prof-slider"
              />
            </div>

            <div className="flex items-center justify-between gap-2 pt-1">
              <div className="flex items-center gap-1.5 text-xs font-medium">
                <Eye size={12} /> Dock edge
              </div>
              <div className="flex gap-1">
                {(['left', 'right'] as const).map((side) => {
                  const active = settings.dockSide === side;
                  return (
                    <button
                      key={side}
                      type="button"
                      onClick={() => {
                        patch({ dockSide: side });
                        onDockNow(side);
                      }}
                      className="px-2.5 py-1 rounded text-[11px] border capitalize"
                      style={{
                        background: active ? 'var(--accent)' : 'var(--bg-muted)',
                        color: active ? '#ffffff' : 'var(--text-main)',
                        borderColor: active ? 'var(--accent)' : 'var(--border-main)',
                      }}
                    >
                      {side}
                    </button>
                  );
                })}
              </div>
            </div>
          </section>

          {/* AI Agent, Model & Effort */}
          <section
            className="rounded-lg border p-3 space-y-2.5"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
                <Cpu size={12} /> Agent &amp; Model
              </div>
              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  onClick={onOpenAgentsFile}
                  className="flex items-center gap-1 text-[10px] px-2 py-0.5 rounded border hover:opacity-80"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-muted)' }}
                  title="Configure built-in or custom ACP CLI agents in ~/.prof-app/agents.json"
                >
                  <Bot size={10} />
                  Edit agents.json
                </button>
                <button
                  type="button"
                  onClick={onRefreshModels}
                  disabled={loadingModels}
                  className="flex items-center gap-1 text-[10px] px-2 py-0.5 rounded border hover:opacity-80 disabled:opacity-40"
                  style={{ borderColor: 'var(--border-main)', background: 'var(--bg-muted)' }}
                >
                  <RefreshCw size={10} className={loadingModels ? 'animate-spin' : ''} />
                  Refresh
                </button>
              </div>
            </div>

            {agents.length > 0 && (
              <div className="space-y-1">
                <label className="text-[11px] font-medium block">Active ACP Agent</label>
                <select
                  value={activeAgent?.id || settings.agent || 'agy'}
                  onChange={(e) => handleAgentChange(e.target.value)}
                  className="w-full text-xs px-2.5 py-1.5 rounded-lg border outline-none"
                  style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--border-main)' }}
                >
                  {agents.map((ag) => (
                    <option key={ag.id} value={ag.id}>
                      {ag.name} ({ag.command}){ag.available ? '' : ' — not on PATH'}
                    </option>
                  ))}
                </select>
                {activeAgent && (
                  <div className="text-[10px] leading-snug" style={{ color: activeAgent.available ? 'var(--text-muted)' : '#f59e0b' }}>
                    {activeAgent.available
                      ? activeAgent.description || `${activeAgent.command} ${activeAgent.args.join(' ')}`
                      : `Executable "${activeAgent.command}" was not found on PATH. Install it or edit agents.json.`}
                  </div>
                )}
              </div>
            )}

            <div className="space-y-1">
              <label className="text-[11px] font-medium block">Active Model</label>
              <select
                value={models.some((m) => m.id === settings.model) ? settings.model : settings.model ? '__custom__' : ''}
                onChange={(e) => {
                  const v = e.target.value;
                  if (v === '__custom__') return;
                  setCustomModel('');
                  patch({ model: v });
                }}
                className="w-full text-xs px-2.5 py-1.5 rounded-lg border outline-none"
                style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--border-main)' }}
              >
                <option value="">{activeAgent ? `${activeAgent.name} Default` : 'Agent Default'} (system configured)</option>
                {models.map((m) => (
                  <option key={m.id} value={m.id}>
                    {m.name} ({m.id})
                  </option>
                ))}
                {settings.model && !models.some((m) => m.id === settings.model) && (
                  <option value="__custom__">Custom: {settings.model}</option>
                )}
              </select>
            </div>

            <div className="space-y-1">
              <label className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                Or custom model ID
              </label>
              <div className="flex gap-1.5">
                <input
                  type="text"
                  value={customModel}
                  onChange={(e) => setCustomModel(e.target.value)}
                  placeholder="e.g. claude-sonnet-4-6"
                  className="flex-1 text-xs px-2.5 py-1 rounded-lg border outline-none"
                  style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--border-main)' }}
                />
                <button
                  type="button"
                  onClick={() => patch({ model: customModel.trim() })}
                  className="px-2.5 py-1 rounded-lg text-[11px] font-medium border hover:opacity-85"
                  style={{ background: 'var(--bg-muted)', borderColor: 'var(--border-main)' }}
                >
                  Apply
                </button>
              </div>
            </div>

            <div className="flex items-center justify-between gap-2 pt-0.5">
              <div>
                <span className="text-xs font-medium">Reasoning effort</span>
                {activeAgent && !activeAgent.supportsEffort && (
                  <div className="text-[10px]" style={{ color: 'var(--text-muted)' }}>
                    Not configured for {activeAgent.name}
                  </div>
                )}
              </div>
              <div className="flex gap-1 flex-wrap justify-end">
                {EFFORTS.map((ef) => {
                  const active = settings.effort === ef.id;
                  const disabled = !!activeAgent && !activeAgent.supportsEffort;
                  return (
                    <button
                      key={ef.id || 'default'}
                      type="button"
                      disabled={disabled}
                      onClick={() => patch({ effort: ef.id })}
                      className="px-2 py-0.5 rounded text-[11px] border disabled:opacity-40"
                      style={{
                        background: active ? 'var(--accent)' : 'var(--bg-muted)',
                        color: active ? '#ffffff' : 'var(--text-main)',
                        borderColor: active ? 'var(--accent)' : 'var(--border-main)',
                      }}
                    >
                      {ef.label}
                    </button>
                  );
                })}
              </div>
            </div>
          </section>

          {/* Learning & Personas */}
          <section
            className="rounded-lg border p-3 space-y-2.5"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
          >
            <div className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
              <Sparkles size={12} /> Behavior &amp; Storage
            </div>

            <ToggleRow
              label="Auto-open tab on new subject"
              hint="Automatically forks a fresh tab when you pivot to a new topic"
              checked={settings.autoFork}
              onToggle={(v) => patch({ autoFork: v })}
            />

            <div className="space-y-1 pt-0.5">
              <div className="flex justify-between text-[11px]">
                <span className="font-medium">Reply Length</span>
                <span className="font-mono" style={{ color: 'var(--accent)' }}>
                  {LENGTH_LABELS[settings.replyLength] || 'Balanced'}
                </span>
              </div>
              <input
                type="range"
                min={1}
                max={5}
                step={1}
                value={settings.replyLength || 3}
                onChange={(e) => patch({ replyLength: Number(e.target.value) })}
                className="w-full prof-slider"
              />
              <div className="flex justify-between text-[9px]" style={{ color: 'var(--text-muted)' }}>
                <span>Terse</span>
                <span>Brief</span>
                <span>Balanced</span>
                <span>Detailed</span>
                <span>Deep Dive</span>
              </div>
            </div>

            <div className="space-y-1">
              <label className="text-[11px] font-medium block">Default Prof for new tabs</label>
              <select
                value={settings.defaultProfId}
                onChange={(e) => patch({ defaultProfId: e.target.value })}
                className="w-full text-xs px-2.5 py-1.5 rounded-lg border outline-none"
                style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--border-main)' }}
              >
                <option value="auto">Auto-detect by topic</option>
                {profs.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name} — {p.title}
                  </option>
                ))}
              </select>
            </div>

            <div className="space-y-1">
              <label className="text-[11px] font-medium block">Lessons Folder</label>
              <div className="flex gap-1.5">
                <div
                  className="flex-1 text-xs px-2.5 py-1 rounded-lg border font-mono truncate"
                  style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
                  title={settings.lessonsDir}
                >
                  {settings.lessonsDir}
                </div>
                <button
                  type="button"
                  onClick={onPickLessonsDir}
                  className="px-2.5 py-1 rounded-lg text-[11px] font-medium border hover:opacity-85 shrink-0"
                  style={{ background: 'var(--bg-muted)', borderColor: 'var(--border-main)' }}
                >
                  Choose...
                </button>
              </div>
            </div>

            <div className="flex gap-2 pt-1">
              <button
                type="button"
                onClick={onOpenProfsFile}
                className="flex-1 flex items-center justify-center gap-1.5 py-1.5 px-2 rounded-lg border text-[11px] font-medium hover:opacity-80"
                style={{ background: 'var(--bg-muted)', borderColor: 'var(--border-main)' }}
              >
                <UserCog size={12} /> Edit profs.json
              </button>
              <button
                type="button"
                onClick={onOpenLessonsFolder}
                className="flex-1 flex items-center justify-center gap-1.5 py-1.5 px-2 rounded-lg border text-[11px] font-medium hover:opacity-80"
                style={{ background: 'var(--bg-muted)', borderColor: 'var(--border-main)' }}
              >
                <FolderOpen size={12} /> Lessons Folder
              </button>
            </div>

            <button
              type="button"
              onClick={onRestartBackend}
              className="w-full flex items-center justify-center gap-1.5 py-1.5 px-2 rounded-lg border text-[11px] font-medium hover:opacity-80"
              style={{ background: 'var(--bg-muted)', borderColor: 'var(--border-main)' }}
            >
              <RefreshCw size={12} /> Restart AI Backend
            </button>
          </section>
        </div>
      </div>
    </div>
  );
};
