import React, { useCallback, useEffect, useRef, useState } from 'react';
import { api } from './api';
import type { Lesson, ModelInfo, Prof, Session, Settings, ThemeMode } from './types';
import { MarkdownView } from './components/MarkdownView';
import { Sidebar } from './components/Sidebar';
import { Composer } from './components/Composer';
import { SettingsModal } from './components/SettingsModal';
import {
  ArrowLeftToLine,
  ArrowRightToLine,
  Award,
  Contrast,
  Cpu,
  Ghost,
  GraduationCap,
  Minus,
  Moon,
  MoreVertical,
  PanelLeft,
  Pin,
  Plus,
  Save,
  SlidersHorizontal,
  Square,
  Sun,
  X,
} from 'lucide-react';

const DEFAULT_SETTINGS: Settings = {
  theme: 'dark',
  ghostMode: true,
  ghostOpacity: 0.22,
  activeOpacity: 1.0,
  fadeDelayMs: 500,
  showVisibilityBar: true,
  alwaysOnTop: true,
  model: '',
  effort: '',
  autoFork: true,
  defaultProfId: 'auto',
  lessonsDir: 'C:\\Notes\\lessons',
  dockSide: 'right',
  fontScale: 1.0,
  replyLength: 3,
};

const THEME_ORDER: ThemeMode[] = ['light', 'dark', 'black'];
const LENGTH_SHORT: Record<number, string> = {
  1: 'Terse',
  2: 'Brief',
  3: 'Balanced',
  4: 'Detailed',
  5: 'Deep',
};

export function App() {
  const [settings, setSettings] = useState<Settings>(DEFAULT_SETTINGS);
  const [settingsLoaded, setSettingsLoaded] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);
  const [models, setModels] = useState<ModelInfo[]>([]);
  const [loadingModels, setLoadingModels] = useState(false);

  const [isNarrow, setIsNarrow] = useState<boolean>(() => window.innerWidth < 720);
  const [sidebarOpen, setSidebarOpen] = useState<boolean>(() => window.innerWidth >= 860);
  const [profs, setProfs] = useState<Prof[]>([]);
  const [sessions, setSessions] = useState<Session[]>([]);
  const [activeId, setActiveId] = useState<string>('');
  const [lessons, setLessons] = useState<Lesson[]>([]);
  const [selectedProfId, setSelectedProfId] = useState<string>('auto');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [lastStats, setLastStats] = useState('');
  const [isGhosted, setIsGhosted] = useState(false);

  const chatEndRef = useRef<HTMLDivElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const fadeTimerRef = useRef<number | null>(null);
  const rampTimerRef = useRef<number | null>(null);
  const saveTimerRef = useRef<number | null>(null);
  const currentAlphaRef = useRef<number>(1.0);
  const pointerInsideRef = useRef<boolean>(true);
  const windowFocusedRef = useRef<boolean>(typeof document !== 'undefined' ? document.hasFocus() : true);
  const wasLandscapeRef = useRef<boolean>(window.innerWidth >= 860);
  const settingsRef = useRef<Settings>(settings);
  const settingsOpenRef = useRef<boolean>(settingsOpen);
  const cancelledRef = useRef<boolean>(false);

  useEffect(() => {
    settingsRef.current = settings;
  }, [settings]);

  useEffect(() => {
    settingsOpenRef.current = settingsOpen;
  }, [settingsOpen]);

  // Smoothly ramp native window opacity for clean ghost transitions.
  const animateOpacityTo = useCallback((target: number) => {
    if (rampTimerRef.current !== null) {
      window.clearInterval(rampTimerRef.current);
      rampTimerRef.current = null;
    }
    const start = currentAlphaRef.current;
    if (Math.abs(start - target) < 0.01) {
      currentAlphaRef.current = target;
      api.setWindowOpacity(target).catch(() => {});
      return;
    }
    const steps = 6;
    let step = 0;
    rampTimerRef.current = window.setInterval(() => {
      step += 1;
      const t = step / steps;
      const val = start + (target - start) * t;
      currentAlphaRef.current = val;
      api.setWindowOpacity(val).catch(() => {});
      if (step >= steps) {
        if (rampTimerRef.current !== null) {
          window.clearInterval(rampTimerRef.current);
          rampTimerRef.current = null;
        }
      }
    }, 22);
  }, []);

  const restoreVisibleOpacity = useCallback(() => {
    if (fadeTimerRef.current !== null) {
      window.clearTimeout(fadeTimerRef.current);
      fadeTimerRef.current = null;
    }
    setIsGhosted(false);
    animateOpacityTo(settingsRef.current.activeOpacity);
  }, [animateOpacityTo]);

  const scheduleFadeIfInactive = useCallback(() => {
    const cfg = settingsRef.current;
    if (!cfg.ghostMode || settingsOpenRef.current) return;
    if (pointerInsideRef.current || windowFocusedRef.current) return;

    if (fadeTimerRef.current !== null) {
      window.clearTimeout(fadeTimerRef.current);
    }
    fadeTimerRef.current = window.setTimeout(() => {
      const latest = settingsRef.current;
      if (
        latest.ghostMode &&
        !settingsOpenRef.current &&
        !pointerInsideRef.current &&
        !windowFocusedRef.current
      ) {
        setIsGhosted(true);
        animateOpacityTo(latest.ghostOpacity);
      }
    }, Math.max(0, cfg.fadeDelayMs));
  }, [animateOpacityTo]);

  // Apply theme & font scale classes whenever settings change.
  useEffect(() => {
    const root = document.documentElement;
    root.classList.remove('dark', 'black');
    if (settings.theme === 'dark') root.classList.add('dark');
    if (settings.theme === 'black') root.classList.add('black');
    root.style.setProperty('--font-scale', String(settings.fontScale || 1));
  }, [settings.theme, settings.fontScale]);

  // Responsive sidebar threshold: auto-close when crossing landscape -> vertical, auto-open on vertical -> landscape.
  useEffect(() => {
    const onResize = () => {
      const w = window.innerWidth;
      setIsNarrow(w < 720);
      const nowLandscape = w >= 860;
      if (wasLandscapeRef.current && !nowLandscape) {
        setSidebarOpen(false);
      } else if (!wasLandscapeRef.current && nowLandscape) {
        setSidebarOpen(true);
      }
      wasLandscapeRef.current = nowLandscape;
    };
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, []);

  // Alt+Tab / window focus-aware Ghost Mode: bring window back to active opacity on focus, fade on blur if cursor is away.
  useEffect(() => {
    const onFocus = () => {
      windowFocusedRef.current = true;
      restoreVisibleOpacity();
    };
    const onBlur = () => {
      windowFocusedRef.current = false;
      scheduleFadeIfInactive();
    };
    window.addEventListener('focus', onFocus);
    window.addEventListener('blur', onBlur);
    return () => {
      window.removeEventListener('focus', onFocus);
      window.removeEventListener('blur', onBlur);
    };
  }, [restoreVisibleOpacity, scheduleFadeIfInactive]);

  // Close utility popover menu on click-away or Escape.
  useEffect(() => {
    if (!menuOpen) return;
    const onDown = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        setMenuOpen(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setMenuOpen(false);
    };
    document.addEventListener('mousedown', onDown);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onDown);
      document.removeEventListener('keydown', onKey);
    };
  }, [menuOpen]);

  const loadModels = useCallback(async () => {
    setLoadingModels(true);
    try {
      const m = await api.listModels();
      setModels(m || []);
    } catch {
      // fallback handled by backend
    } finally {
      setLoadingModels(false);
    }
  }, []);

  // Initial warm load
  useEffect(() => {
    (async () => {
      try {
        const [p, s, l, cfg] = await Promise.all([
          api.listProfs(),
          api.listSessions(),
          api.listLessons(),
          api.getSettings(),
        ]);
        setProfs(p || []);
        setLessons(l || []);
        if (cfg) {
          setSettings(cfg);
          setSelectedProfId(cfg.defaultProfId || 'auto');
          currentAlphaRef.current = cfg.activeOpacity || 1.0;
        }
        setSettingsLoaded(true);

        if (s && s.length > 0) {
          setSessions(s);
          const firstActive = s.find((x) => !x.archived) || s[0];
          setActiveId(firstActive.id);
        } else {
          const created = await api.createSession('New Session', cfg?.defaultProfId || 'dev');
          setSessions([created]);
          setActiveId(created.id);
        }

        loadModels();
      } catch (e) {
        setError(String(e));
        setSettingsLoaded(true);
      }
    })();
  }, [loadModels]);

  // Sync opacity immediately when ghost settings or modal state changes.
  useEffect(() => {
    if (!settingsLoaded) return;
    if (!settings.ghostMode || settingsOpen || pointerInsideRef.current || windowFocusedRef.current) {
      setIsGhosted(false);
      animateOpacityTo(settings.activeOpacity);
    } else if (isGhosted) {
      animateOpacityTo(settings.ghostOpacity);
    }
  }, [
    settingsLoaded,
    settings.ghostMode,
    settings.activeOpacity,
    settings.ghostOpacity,
    settingsOpen,
    isGhosted,
    animateOpacityTo,
  ]);

  const handlePointerEnter = () => {
    pointerInsideRef.current = true;
    restoreVisibleOpacity();
  };

  const handlePointerLeave = () => {
    pointerInsideRef.current = false;
    scheduleFadeIfInactive();
  };

  const updateSettings = useCallback((next: Settings, immediate = false) => {
    setSettings(next);
    if (saveTimerRef.current !== null) {
      window.clearTimeout(saveTimerRef.current);
    }
    const persist = () => {
      api.saveSettings(next).catch((e) => setError(String(e)));
    };
    if (immediate) {
      persist();
    } else {
      saveTimerRef.current = window.setTimeout(persist, 160);
    }
  }, []);

  useEffect(() => {
    chatEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [sessions, activeId, busy]);

  const activeSession = sessions.find((s) => s.id === activeId);
  const activeProf = profs.find((p) => p.id === activeSession?.profId);

  const refreshLessons = async () => {
    const l = await api.listLessons();
    setLessons(l || []);
  };

  const handleNewTab = async () => {
    const profChoice = selectedProfId || settings.defaultProfId || 'auto';
    const created = await api.createSession('New Session', profChoice);
    setSessions((prev) => [created, ...prev]);
    setActiveId(created.id);
    setSelectedProfId(settings.defaultProfId || 'auto');
  };

  const handleArchive = async (id: string, archived: boolean) => {
    await api.archiveSession(id, archived);
    setSessions((prev) => prev.map((s) => (s.id === id ? { ...s, archived } : s)));
    if (archived && id === activeId) {
      const next = sessions.find((s) => s.id !== id && !s.archived);
      if (next) setActiveId(next.id);
    }
  };

  const handleStop = async () => {
    cancelledRef.current = true;
    try {
      await api.stopAsk();
    } catch {
      // ignore if already finished
    }
  };

  const handleSend = async (prompt: string, mode: string, overrideSession?: Session) => {
    const targetSession = overrideSession || activeSession;
    if (!targetSession) return;
    cancelledRef.current = false;
    setError('');
    setBusy(true);

    const displayPrompt = prompt.trim() || (mode === 'Quiz' ? 'Quiz me on this session' : mode);
    const optimisticUserMsg = {
      id: `opt-${Date.now()}`,
      role: 'user' as const,
      content: displayPrompt,
      timestamp: new Date().toISOString(),
    };

    setSessions((prev) =>
      prev.map((s) =>
        s.id === targetSession.id
          ? { ...s, messages: [...s.messages, optimisticUserMsg] }
          : s,
      ),
    );

    try {
      const profChoice =
        targetSession.messages.length === 0 ? selectedProfId : targetSession.profId;
      const res = await api.ask({
        sessionId: targetSession.id,
        prompt,
        mode,
        profId: profChoice,
        model: settings.model,
        replyLength: settings.replyLength || 3,
      });
      setSessions((prev) => {
        const filtered = prev.filter((s) => s.id !== res.session.id);
        const updatedParent = res.parentSession
          ? filtered.map((s) => (s.id === res.parentSession!.id ? res.parentSession! : s))
          : filtered;
        return [res.session, ...updatedParent];
      });
      setActiveId(res.session.id);
      if (res.savedLesson) {
        await refreshLessons();
      }
      setLastStats(`${res.tokensUsed} tok · ${res.durationSec.toFixed(1)}s`);
    } catch (e) {
      const msg = String(e);
      if (cancelledRef.current || msg.toLowerCase().includes('stopped by user')) {
        setLastStats('Stopped');
      } else {
        setError(msg);
      }
    } finally {
      setBusy(false);
    }
  };

  const handleReviewLesson = async (lesson: Lesson) => {
    const raw = await api.readLesson(lesson.slug);
    const created = await api.createSession(`Review: ${lesson.title}`, 'dev');
    setSessions((prev) => [created, ...prev]);
    setActiveId(created.id);
    if (isNarrow) setSidebarOpen(false);
    await handleSend(`Quiz me on this lesson:\n\n${raw}`, 'review', created);
  };

  const cycleTheme = () => {
    const idx = THEME_ORDER.indexOf(settings.theme);
    const nextTheme = THEME_ORDER[(idx + 1) % THEME_ORDER.length];
    updateSettings({ ...settings, theme: nextTheme }, true);
  };

  const themeIcon = () => {
    if (settings.theme === 'light') return <Sun size={13} />;
    if (settings.theme === 'dark') return <Moon size={13} />;
    return <Contrast size={13} />;
  };

  const openTabs = sessions.filter((s) => !s.archived).slice(0, 14);
  const activeModelLabel =
    models.find((m) => m.id === settings.model)?.name || settings.model || 'Default model';
  const canQuizOrSave = !busy && !!activeSession && activeSession.messages.length > 0;

  return (
    <div
      className="flex flex-col h-screen overflow-hidden border"
      style={{ borderColor: 'var(--border-main)' }}
      onMouseEnter={handlePointerEnter}
      onMouseLeave={handlePointerLeave}
    >
      {/* Row 1: Slim Frameless Title / Utility Bar */}
      <header
        className="drag-region flex items-center justify-between gap-2 px-2 py-1 border-b shrink-0"
        style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--border-main)' }}
      >
        <div className="no-drag flex items-center gap-1.5 min-w-0">
          <button
            type="button"
            onClick={() => setSidebarOpen(!sidebarOpen)}
            className="p-1.5 rounded hover:opacity-75 shrink-0"
            title="Toggle sidebar"
          >
            <PanelLeft size={14} />
          </button>

          <div className="flex items-center gap-1.5 text-xs font-semibold truncate">
            <span
              className="w-2 h-2 rounded-full shrink-0"
              style={{ background: activeProf?.accent || '#d97706' }}
            />
            <span className="truncate">{activeProf?.name || 'Prof'}</span>
            {!isNarrow && activeProf && (
              <span className="font-normal truncate" style={{ color: 'var(--text-muted)' }}>
                · {activeProf.title}
              </span>
            )}
          </div>
        </div>

        {/* Right Utilities + Window Chrome */}
        <div className="no-drag flex items-center gap-0.5 shrink-0">
          {!isNarrow ? (
            <>
              <button
                type="button"
                onClick={() => handleSend('', 'Quiz')}
                disabled={!canQuizOrSave}
                className="p-1.5 rounded hover:opacity-75 disabled:opacity-35"
                title="Quiz me on this session"
              >
                <GraduationCap size={13} />
              </button>
              <button
                type="button"
                onClick={() => handleSend('Save this lesson.', 'save')}
                disabled={!canQuizOrSave}
                className="p-1.5 rounded hover:opacity-75 disabled:opacity-35"
                title="Save lesson"
              >
                <Save size={13} />
              </button>
              <button
                type="button"
                onClick={() => updateSettings({ ...settings, ghostMode: !settings.ghostMode }, true)}
                className="p-1.5 rounded hover:opacity-75"
                style={{ color: settings.ghostMode ? '#d97706' : 'inherit' }}
                title={`Ghost Mode: ${settings.ghostMode ? 'ON' : 'OFF'}`}
              >
                <Ghost size={13} />
              </button>
              <button
                type="button"
                onClick={() => updateSettings({ ...settings, alwaysOnTop: !settings.alwaysOnTop }, true)}
                className="p-1.5 rounded hover:opacity-75"
                style={{ color: settings.alwaysOnTop ? '#d97706' : 'inherit' }}
                title={`Always on Top: ${settings.alwaysOnTop ? 'ON' : 'OFF'}`}
              >
                <Pin size={13} />
              </button>
              <button
                type="button"
                onClick={cycleTheme}
                className="p-1.5 rounded hover:opacity-75"
                title={`Theme: ${settings.theme} (click to cycle)`}
              >
                {themeIcon()}
              </button>
              <button
                type="button"
                onClick={() => setSettingsOpen(true)}
                className="p-1.5 rounded hover:opacity-75"
                title="Open Settings"
              >
                <SlidersHorizontal size={13} />
              </button>
            </>
          ) : (
            <div className="relative" ref={menuRef}>
              <button
                type="button"
                onClick={() => setMenuOpen((o) => !o)}
                className="p-1.5 rounded hover:opacity-75"
                title="Actions & settings"
                aria-expanded={menuOpen}
              >
                <MoreVertical size={14} />
              </button>

              {menuOpen && (
                <div
                  className="absolute right-0 top-full mt-1 w-48 rounded-lg border shadow-xl py-1 z-50 text-xs"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                >
                  <button
                    type="button"
                    disabled={!canQuizOrSave}
                    onClick={() => {
                      setMenuOpen(false);
                      handleSend('', 'Quiz');
                    }}
                    className="w-full flex items-center justify-between px-3 py-1.5 hover:opacity-80 disabled:opacity-35 text-left"
                  >
                    <span className="flex items-center gap-2">
                      <GraduationCap size={13} /> Quiz Session
                    </span>
                  </button>
                  <button
                    type="button"
                    disabled={!canQuizOrSave}
                    onClick={() => {
                      setMenuOpen(false);
                      handleSend('Save this lesson.', 'save');
                    }}
                    className="w-full flex items-center justify-between px-3 py-1.5 hover:opacity-80 disabled:opacity-35 text-left"
                  >
                    <span className="flex items-center gap-2">
                      <Save size={13} /> Save Lesson
                    </span>
                  </button>
                  <div className="my-1 border-t" style={{ borderColor: 'var(--border-main)' }} />
                  <button
                    type="button"
                    onClick={() => {
                      updateSettings({ ...settings, ghostMode: !settings.ghostMode }, true);
                      setMenuOpen(false);
                    }}
                    className="w-full flex items-center justify-between px-3 py-1.5 hover:opacity-80 text-left"
                  >
                    <span className="flex items-center gap-2">
                      <Ghost size={13} /> Ghost Mode
                    </span>
                    <span
                      className="text-[10px] font-mono"
                      style={{ color: settings.ghostMode ? '#d97706' : 'var(--text-muted)' }}
                    >
                      {settings.ghostMode ? 'ON' : 'OFF'}
                    </span>
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      updateSettings({ ...settings, alwaysOnTop: !settings.alwaysOnTop }, true);
                      setMenuOpen(false);
                    }}
                    className="w-full flex items-center justify-between px-3 py-1.5 hover:opacity-80 text-left"
                  >
                    <span className="flex items-center gap-2">
                      <Pin size={13} /> Always on Top
                    </span>
                    <span
                      className="text-[10px] font-mono"
                      style={{ color: settings.alwaysOnTop ? '#d97706' : 'var(--text-muted)' }}
                    >
                      {settings.alwaysOnTop ? 'ON' : 'OFF'}
                    </span>
                  </button>
                  <button
                    type="button"
                    onClick={() => cycleTheme()}
                    className="w-full flex items-center justify-between px-3 py-1.5 hover:opacity-80 text-left"
                  >
                    <span className="flex items-center gap-2">
                      {themeIcon()} Theme
                    </span>
                    <span className="text-[10px] capitalize" style={{ color: 'var(--text-muted)' }}>
                      {settings.theme}
                    </span>
                  </button>
                  <div className="my-1 border-t" style={{ borderColor: 'var(--border-main)' }} />
                  <button
                    type="button"
                    onClick={() => {
                      setMenuOpen(false);
                      setSettingsOpen(true);
                    }}
                    className="w-full flex items-center gap-2 px-3 py-1.5 hover:opacity-80 text-left font-medium"
                  >
                    <SlidersHorizontal size={13} /> Settings...
                  </button>
                </div>
              )}
            </div>
          )}

          <span className="mx-0.5 h-3.5 w-px" style={{ background: 'var(--border-main)' }} />

          <button
            type="button"
            onClick={() => api.minimizeWindow()}
            className="p-1.5 rounded hover:opacity-75"
            title="Minimize"
          >
            <Minus size={12} />
          </button>
          <button
            type="button"
            onClick={() => api.toggleMaximizeWindow()}
            className="p-1.5 rounded hover:opacity-75"
            title="Maximize / Restore"
          >
            <Square size={11} />
          </button>
          <button
            type="button"
            onClick={() => api.closeWindow()}
            className="p-1.5 rounded hover:bg-red-500/20 hover:text-red-400"
            title="Close"
          >
            <X size={13} />
          </button>
        </div>
      </header>

      {/* Row 2: Dedicated Full-Width Session Tab Row */}
      <div
        className="tab-strip flex items-center gap-1 px-2 py-1 border-b overflow-x-auto shrink-0"
        style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--border-main)' }}
      >
        {openTabs.map((t) => {
          const isActive = t.id === activeId;
          const p = profs.find((x) => x.id === t.profId);
          return (
            <div
              key={t.id}
              onClick={() => setActiveId(t.id)}
              className="flex items-center gap-1.5 px-2.5 py-1 rounded-md text-xs cursor-pointer shrink-0 max-w-[145px] border"
              style={{
                background: isActive ? 'var(--bg-card)' : 'transparent',
                borderColor: isActive ? 'var(--border-main)' : 'transparent',
                fontWeight: isActive ? 600 : 400,
              }}
              title={t.title}
            >
              <span
                className="w-1.5 h-1.5 rounded-full shrink-0"
                style={{ background: p?.accent || '#d97706' }}
              />
              <span className="truncate">{t.title}</span>
              {openTabs.length > 1 && (
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    handleArchive(t.id, true);
                  }}
                  className="opacity-50 hover:opacity-100"
                  title="Close tab"
                >
                  <X size={10} />
                </button>
              )}
            </div>
          );
        })}

        <button
          type="button"
          onClick={handleNewTab}
          className="p-1 rounded hover:opacity-75 shrink-0"
          title="New session"
        >
          <Plus size={14} />
        </button>
      </div>

      {/* Row 3: Visibility & Length Control Bar */}
      {settings.showVisibilityBar && (
        <div
          className="flex flex-wrap items-center justify-between gap-x-2.5 gap-y-1 px-2.5 py-1.5 border-b text-[10px] shrink-0"
          style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
        >
          <div className="flex items-center gap-2 min-w-0 flex-wrap">
            <button
              type="button"
              onClick={() => updateSettings({ ...settings, ghostMode: !settings.ghostMode }, true)}
              className="flex items-center gap-1 px-1.5 py-0.5 rounded border font-medium shrink-0 transition"
              style={{
                background: settings.ghostMode ? 'rgba(217, 119, 6, 0.14)' : 'var(--bg-card)',
                borderColor: settings.ghostMode ? '#d97706' : 'var(--border-main)',
                color: settings.ghostMode ? '#f59e0b' : 'var(--text-muted)',
              }}
              title="Toggle Ghost Mode (fade when unfocused & cursor away)"
            >
              <Ghost size={10} />
              <span>{settings.ghostMode ? 'Ghost ON' : 'Ghost OFF'}</span>
            </button>

            <div className="flex items-center gap-1.5 shrink-0" title="Idle opacity when unfocused & cursor away (5%–100%)">
              <span>Idle</span>
              <input
                type="range"
                min={5}
                max={100}
                step={1}
                value={Math.round(settings.ghostOpacity * 100)}
                onChange={(e) =>
                  updateSettings({ ...settings, ghostOpacity: Number(e.target.value) / 100 })
                }
                className="w-14 prof-slider"
              />
              <span className="font-mono w-7 text-right">
                {Math.round(settings.ghostOpacity * 100)}%
              </span>
            </div>

            <div
              className="flex items-center gap-1.5 shrink-0"
              title="Reply length (applies on the very next reply)"
            >
              <span>Len</span>
              <input
                type="range"
                min={1}
                max={5}
                step={1}
                value={settings.replyLength || 3}
                onChange={(e) =>
                  updateSettings({ ...settings, replyLength: Number(e.target.value) })
                }
                className="w-14 prof-slider"
              />
              <span className="font-medium w-12 truncate" style={{ color: 'var(--text-main)' }}>
                {LENGTH_SHORT[settings.replyLength || 3]}
              </span>
            </div>
          </div>

          <div className="flex items-center gap-1.5 min-w-0">
            <button
              type="button"
              onClick={() => setSettingsOpen(true)}
              className="flex items-center gap-1 px-1.5 py-0.5 rounded border truncate max-w-[130px] hover:opacity-85"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)', color: 'var(--text-main)' }}
              title={`Active model: ${activeModelLabel} (click to change)`}
            >
              <Cpu size={10} className="shrink-0" style={{ color: 'var(--accent)' }} />
              <span className="truncate">{activeModelLabel}</span>
            </button>

            <button
              type="button"
              onClick={() => {
                const nextSide = settings.dockSide === 'right' ? 'left' : 'right';
                updateSettings({ ...settings, dockSide: nextSide }, true);
                api.dockWindow(nextSide);
              }}
              className="p-1 rounded border hover:opacity-85 shrink-0"
              style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              title={`Docked ${settings.dockSide} — click to snap to opposite edge`}
            >
              {settings.dockSide === 'right' ? (
                <ArrowLeftToLine size={10} />
              ) : (
                <ArrowRightToLine size={10} />
              )}
            </button>
          </div>
        </div>
      )}

      {/* Main Content */}
      <div className="flex flex-1 min-h-0 relative">
        {sidebarOpen && isNarrow && (
          <div
            className="absolute inset-0 z-20 bg-black/45"
            onClick={() => setSidebarOpen(false)}
          />
        )}

        {sidebarOpen && (
          <div className={isNarrow ? 'absolute inset-y-0 left-0 z-30 flex shadow-2xl' : 'flex'}>
            <Sidebar
              sessions={sessions}
              activeSessionId={activeId}
              profs={profs}
              lessons={lessons}
              onSelectSession={(id) => {
                setActiveId(id);
                if (isNarrow) setSidebarOpen(false);
              }}
              onArchiveSession={handleArchive}
              onReviewLesson={handleReviewLesson}
              onOpenFolder={() => api.openLessonsFolder()}
              onOpenIndex={() => api.openIndexFile()}
            />
          </div>
        )}

        <main className="flex-1 flex flex-col min-w-0">
          {/* Session Tags Strip */}
          {activeSession?.tags && activeSession.tags.length > 0 && (
            <div
              className="px-4 py-1 border-b text-[10px] flex items-center justify-end gap-2"
              style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
            >
              <span>{activeSession.tags.map((t) => `#${t}`).join(' ')}</span>
            </div>
          )}

          {/* Messages */}
          <div className="flex-1 overflow-y-auto px-4 py-4 space-y-4">
            {(!activeSession || activeSession.messages.length === 0) && (
              <div className="h-full flex flex-col items-center justify-center text-center max-w-sm mx-auto space-y-2 opacity-80">
                <div className="text-lg font-semibold">Ask Prof anything</div>
                <p className="text-xs" style={{ color: 'var(--text-muted)' }}>
                  <strong>Dev</strong> teaches software &amp; tooling. <strong>Phil</strong> teaches philosophy &amp; mental models. New subjects automatically open their own tab.
                </p>
              </div>
            )}

            {activeSession?.messages.map((m, idx) => {
              const nextMsg = activeSession.messages[idx + 1];
              const pinnedCorrections = m.role === 'user' ? nextMsg?.corrections : undefined;

              return (
                <div key={m.id} className="space-y-1.5">
                  {m.role === 'user' ? (
                    <div className="flex flex-col items-end gap-1">
                      <div
                        className="rounded-2xl rounded-br-sm px-3.5 py-2 text-sm max-w-[85%] border"
                        style={{ background: 'var(--bg-muted)', borderColor: 'var(--border-main)' }}
                      >
                        {m.content}
                      </div>
                      {pinnedCorrections && pinnedCorrections.length > 0 && (
                        <div
                          className="text-[11px] px-3 py-1.5 rounded-lg border max-w-[85%]"
                          style={{
                            background: 'var(--bg-card)',
                            borderColor: '#d97706',
                            color: 'var(--text-muted)',
                          }}
                        >
                          <div className="font-semibold text-[10px] uppercase tracking-wide text-amber-500 mb-0.5">
                            Correction corner
                          </div>
                          {pinnedCorrections.map((c, ci) => (
                            <div key={ci}>{c}</div>
                          ))}
                        </div>
                      )}
                    </div>
                  ) : (
                    <div
                      className="rounded-xl px-4 py-3 border space-y-2"
                      style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                    >
                      <MarkdownView content={m.content} dark={settings.theme !== 'light'} />
                      {m.review && (
                        <div
                          className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full border text-[11px] font-semibold"
                          style={{
                            borderColor: '#d97706',
                            background: 'rgba(217, 119, 6, 0.12)',
                            color: '#f59e0b',
                          }}
                        >
                          <Award size={12} />
                          <span>
                            Quiz Score: {m.review.score} / {m.review.of}
                          </span>
                        </div>
                      )}
                    </div>
                  )}
                </div>
              );
            })}

            {busy && (
              <div
                className="rounded-xl px-4 py-3 border text-xs flex items-center justify-between gap-2"
                style={{
                  background: 'var(--bg-card)',
                  borderColor: 'var(--border-main)',
                  color: 'var(--text-muted)',
                }}
              >
                <span className="flex items-center gap-2">
                  <span className="w-2 h-2 rounded-full bg-amber-500 animate-pulse" />
                  <span>{activeProf?.name || 'Prof'} is thinking...</span>
                </span>
                <button
                  type="button"
                  onClick={handleStop}
                  className="px-2 py-0.5 rounded border text-[10px] font-medium hover:opacity-85"
                  style={{
                    borderColor: 'rgba(220, 38, 38, 0.5)',
                    background: 'rgba(220, 38, 38, 0.12)',
                    color: '#f87171',
                  }}
                >
                  Stop
                </button>
              </div>
            )}

            {error && (
              <div className="text-xs text-red-400 border border-red-500/40 bg-red-500/10 rounded-lg px-3 py-2">
                {error}
              </div>
            )}
            <div ref={chatEndRef} />
          </div>

          <Composer
            profs={profs}
            selectedProfId={
              activeSession && activeSession.messages.length > 0
                ? activeSession.profId
                : selectedProfId
            }
            onChangeProf={(id) => setSelectedProfId(id)}
            onSend={handleSend}
            onStop={handleStop}
            busy={busy}
            lastStats={lastStats}
          />
        </main>
      </div>

      {settingsOpen && (
        <SettingsModal
          settings={settings}
          models={models}
          profs={profs}
          loadingModels={loadingModels}
          onRefreshModels={loadModels}
          onChange={(next) => updateSettings(next, true)}
          onDockNow={(side) => api.dockWindow(side)}
          onOpenProfsFile={() => api.openProfsFile()}
          onOpenLessonsFolder={() => api.openLessonsFolder()}
          onClose={() => setSettingsOpen(false)}
        />
      )}
    </div>
  );
}

export default App;
