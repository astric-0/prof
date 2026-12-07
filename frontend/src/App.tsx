import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { api } from './api';
import { sanitizeStreamingDisplay } from './streaming';
import type {
  AgentInfo,
  Lesson,
  ModelInfo,
  Prof,
  Session,
  Settings,
  StreamEventPayload,
  ThemeMode,
  ToolChip,
  TurnDonePayload,
} from './types';
import { MarkdownView } from './components/MarkdownView';
import { Sidebar } from './components/Sidebar';
import { Composer } from './components/Composer';
import { SettingsModal } from './components/SettingsModal';
import { EventsOn } from '../wailsjs/runtime/runtime';
import {
  AlignLeft,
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
  RotateCcw,
  Save,
  ShieldAlert,
  SlidersHorizontal,
  Square,
  Sun,
  Undo2,
  Wrench,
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
  agent: 'agy',
  model: '',
  agentModels: {},
  effort: '',
  autoFork: true,
  defaultProfId: 'auto',
  lessonsDir: 'C:\\Notes\\lessons',
  dockSide: 'right',
  fontScale: 1.0,
  replyLength: 3,
  hotkey: 'Shift+Alt+P',
  launchHotkey: 'Ctrl+Alt+P',
};

const THEME_ORDER: ThemeMode[] = ['light', 'dark', 'black'];
const LENGTH_SHORT: Record<number, string> = {
  1: 'Terse',
  2: 'Brief',
  3: 'Balanced',
  4: 'Detailed',
  5: 'Deep',
};

type TopBarItemId =
  | 'quiz'
  | 'save'
  | 'ghost'
  | 'len'
  | 'model'
  | 'dock'
  | 'theme'
  | 'settings';

const TOP_BAR_ITEMS: TopBarItemId[] = [
  'quiz',
  'save',
  'ghost',
  'len',
  'model',
  'dock',
  'theme',
  'settings',
];

export function App() {
  const [settings, setSettings] = useState<Settings>(DEFAULT_SETTINGS);
  const [settingsLoaded, setSettingsLoaded] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);
  const [ghostPopoverOpen, setGhostPopoverOpen] = useState(false);
  const [lenPopoverOpen, setLenPopoverOpen] = useState(false);
  const [visibleTopCount, setVisibleTopCount] = useState<number>(TOP_BAR_ITEMS.length);
  const [agents, setAgents] = useState<AgentInfo[]>([]);
  const [models, setModels] = useState<ModelInfo[]>([]);
  const [loadingModels, setLoadingModels] = useState(false);

  const [isNarrow, setIsNarrow] = useState<boolean>(() => window.innerWidth < 720);
  const [sidebarOpen, setSidebarOpen] = useState<boolean>(() => window.innerWidth >= 860);
  const [profs, setProfs] = useState<Prof[]>([]);
  const [sessions, setSessions] = useState<Session[]>([]);
  const [activeId, setActiveId] = useState<string>('');
  const [lessons, setLessons] = useState<Lesson[]>([]);
  const [selectedProfId, setSelectedProfId] = useState<string>('auto');
  const [busyBySession, setBusyBySession] = useState<Record<string, boolean>>({});
  const [streamBySession, setStreamBySession] = useState<
    Record<
      string,
      {
        messageId: string;
        body: string;
        thought: string;
        tools: ToolChip[];
        tokensUsed?: number;
        contextSize?: number;
      }
    >
  >({});
  const [errorBySession, setErrorBySession] = useState<Record<string, string>>({});
  const [statsBySession, setStatsBySession] = useState<Record<string, string>>({});
  const [engineMode, setEngineMode] = useState<string>('acp');
  const [activeAgentName, setActiveAgentName] = useState<string>('');
  const [isGhosted, setIsGhosted] = useState(false);

  const chatEndRef = useRef<HTMLDivElement>(null);
  const headerRef = useRef<HTMLElement>(null);
  const leftHeaderRef = useRef<HTMLDivElement>(null);
  const measureItemsRef = useRef<HTMLDivElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const ghostPopoverRef = useRef<HTMLDivElement>(null);
  const lenPopoverRef = useRef<HTMLDivElement>(null);
  const fadeTimerRef = useRef<number | null>(null);
  const rampTimerRef = useRef<number | null>(null);
  const saveTimerRef = useRef<number | null>(null);
  const currentAlphaRef = useRef<number>(1.0);
  const pointerInsideRef = useRef<boolean>(true);
  const windowFocusedRef = useRef<boolean>(typeof document !== 'undefined' ? document.hasFocus() : true);
  const wasLandscapeRef = useRef<boolean>(window.innerWidth >= 860);
  const settingsRef = useRef<Settings>(settings);
  const settingsOpenRef = useRef<boolean>(settingsOpen);
  const activeIdRef = useRef<string>(activeId);

  useEffect(() => {
    activeIdRef.current = activeId;
  }, [activeId]);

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
    const offFocus = EventsOn('prof:focus', onFocus);
    return () => {
      window.removeEventListener('focus', onFocus);
      window.removeEventListener('blur', onBlur);
      offFocus();
    };
  }, [restoreVisibleOpacity, scheduleFadeIfInactive]);

  // Close utility popovers & overflow menu on click-away or Escape.
  useEffect(() => {
    if (!menuOpen && !ghostPopoverOpen && !lenPopoverOpen) return;
    const onDown = (e: MouseEvent) => {
      const target = e.target as Node;
      if (menuOpen && menuRef.current && !menuRef.current.contains(target)) {
        setMenuOpen(false);
      }
      if (ghostPopoverOpen && ghostPopoverRef.current && !ghostPopoverRef.current.contains(target)) {
        setGhostPopoverOpen(false);
      }
      if (lenPopoverOpen && lenPopoverRef.current && !lenPopoverRef.current.contains(target)) {
        setLenPopoverOpen(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setMenuOpen(false);
        setGhostPopoverOpen(false);
        setLenPopoverOpen(false);
      }
    };
    document.addEventListener('mousedown', onDown);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onDown);
      document.removeEventListener('keydown', onKey);
    };
  }, [menuOpen, ghostPopoverOpen, lenPopoverOpen]);

  const loadAgents = useCallback(async () => {
    try {
      const ags = await api.listAgents();
      setAgents(ags || []);
    } catch (e) {
      setErrorBySession((prev) => ({ ...prev, [activeIdRef.current || 'global']: String(e) }));
    }
  }, []);

  const loadModels = useCallback(async (agentId?: string) => {
    setLoadingModels(true);
    try {
      const m = agentId ? await api.listModelsForAgent(agentId) : await api.listModels();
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
        const [p, ags, s, l, cfg] = await Promise.all([
          api.listProfs(),
          api.listAgents(),
          api.listSessions(),
          api.listLessons(),
          api.getSettings(),
        ]);
        setProfs(p || []);
        setAgents(ags || []);
        setLessons(l || []);
        if (cfg) {
          setSettings(cfg);
          setSelectedProfId(cfg.defaultProfId || 'auto');
          currentAlphaRef.current = cfg.activeOpacity || 1.0;
          const ag = (ags || []).find((a) => a.id === cfg.agent);
          if (ag) setActiveAgentName(ag.name);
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

        loadModels(cfg?.agent);
      } catch (e) {
        setErrorBySession((prev) => ({ ...prev, global: String(e) }));
        setSettingsLoaded(true);
      }
    })();
  }, [loadModels]);

  // Subscribe to batched streaming events & completion events from the Go engine.
  useEffect(() => {
    const offEvent = EventsOn('prof:event', (ev: StreamEventPayload) => {
      if (!ev || !ev.sessionId) return;
      setStreamBySession((prev) => {
        const cur = prev[ev.sessionId] || {
          messageId: ev.messageId,
          body: '',
          thought: '',
          tools: [],
        };
        if (ev.kind === 'chunk' && ev.text) {
          return { ...prev, [ev.sessionId]: { ...cur, messageId: ev.messageId, body: cur.body + ev.text } };
        }
        if (ev.kind === 'thought' && ev.text) {
          return {
            ...prev,
            [ev.sessionId]: { ...cur, messageId: ev.messageId, thought: cur.thought + ev.text },
          };
        }
        if (ev.kind === 'tool' && ev.tool) {
          const idx = cur.tools.findIndex((t) => ev.tool!.id && t.id === ev.tool!.id);
          const nextTools = [...cur.tools];
          if (idx >= 0) {
            nextTools[idx] = { ...nextTools[idx], ...ev.tool };
          } else {
            nextTools.push(ev.tool);
          }
          return { ...prev, [ev.sessionId]: { ...cur, messageId: ev.messageId, tools: nextTools } };
        }
        if (ev.kind === 'usage') {
          return {
            ...prev,
            [ev.sessionId]: {
              ...cur,
              tokensUsed: ev.tokensUsed || cur.tokensUsed,
              contextSize: ev.contextSize || cur.contextSize,
            },
          };
        }
        return prev;
      });
    });

    const offDone = EventsOn('prof:done', (done: TurnDonePayload) => {
      if (!done || !done.session) return;
      const sourceSid = done.forked && done.parentSession ? done.parentSession.id : done.session.id;

      setBusyBySession((prev) => ({ ...prev, [sourceSid]: false, [done.session.id]: false }));
      setStreamBySession((prev) => {
        const next = { ...prev };
        delete next[sourceSid];
        delete next[done.session.id];
        return next;
      });

      setSessions((prev) => {
        const filtered = prev.filter((s) => s.id !== done.session.id);
        const updatedParent = done.parentSession
          ? filtered.map((s) => (s.id === done.parentSession!.id ? done.parentSession! : s))
          : filtered;
        return [done.session, ...updatedParent];
      });

      if (done.forked && (!activeIdRef.current || activeIdRef.current === done.parentSession?.id)) {
        setActiveId(done.session.id);
      }

      if (done.savedLesson) {
        api.listLessons().then((l) => setLessons(l || [])).catch(() => {});
      }

      if (done.engineMode) {
        setEngineMode(done.engineMode);
      }
      if (done.agentName) {
        setActiveAgentName(done.agentName);
      }

      if (done.stopped) {
        setStatsBySession((prev) => ({ ...prev, [done.session.id]: 'Stopped' }));
      } else if (done.error) {
        setErrorBySession((prev) => ({ ...prev, [done.session.id]: done.error! }));
      } else {
        setErrorBySession((prev) => ({ ...prev, [done.session.id]: '' }));
        const stat = `${done.tokensUsed} tok · ${done.durationSec.toFixed(1)}s`;
        setStatsBySession((prev) => ({
          ...prev,
          [done.session.id]: done.warning ? `${stat} · ⚠ ${done.warning}` : stat,
        }));
      }
    });

    return () => {
      offEvent();
      offDone();
    };
  }, []);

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
    const agentChanged = next.agent !== settingsRef.current.agent;
    setSettings(next);
    if (saveTimerRef.current !== null) {
      window.clearTimeout(saveTimerRef.current);
    }
    const persist = async () => {
      try {
        await api.saveSettings(next);
        if (agentChanged) {
          setEngineMode('acp');
          const ag = agents.find((a) => a.id === next.agent);
          setActiveAgentName(ag?.name || next.agent);
          loadModels(next.agent);
        }
      } catch (e) {
        setErrorBySession((prev) => ({ ...prev, [activeIdRef.current || 'global']: String(e) }));
      }
    };
    if (immediate) {
      void persist();
    } else {
      saveTimerRef.current = window.setTimeout(() => { void persist(); }, 160);
    }
  }, [agents, loadModels]);

  const activeBusy = !!busyBySession[activeId];
  const activeStream = streamBySession[activeId];
  const activeError = errorBySession[activeId] || errorBySession.global || '';
  const activeStats = statsBySession[activeId] || '';

  useEffect(() => {
    chatEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [sessions, activeId, activeBusy, activeStream?.body]);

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

  const handleStop = async (sessionId = activeId) => {
    if (!sessionId) return;
    try {
      await api.stopAsk(sessionId);
    } catch {
      // ignore if already finished
    }
  };

  const applyAck = (ack: { session: Session; assistantId: string }) => {
    setSessions((prev) => {
      const rest = prev.filter((s) => s.id !== ack.session.id);
      return [ack.session, ...rest];
    });
    setActiveId(ack.session.id);
    setBusyBySession((prev) => ({ ...prev, [ack.session.id]: true }));
    setErrorBySession((prev) => ({ ...prev, [ack.session.id]: '' }));
    setStreamBySession((prev) => ({
      ...prev,
      [ack.session.id]: {
        messageId: ack.assistantId,
        body: '',
        thought: '',
        tools: [],
      },
    }));
  };

  const handleSend = async (prompt: string, mode: string, overrideSession?: Session) => {
    const targetSession = overrideSession || activeSession;
    if (!targetSession || busyBySession[targetSession.id]) return;

    try {
      const profChoice =
        targetSession.messages.length === 0 ? selectedProfId : targetSession.profId;
      const ack = await api.ask({
        sessionId: targetSession.id,
        prompt,
        mode,
        profId: profChoice,
        model: settings.model,
        replyLength: settings.replyLength || 3,
      });
      applyAck(ack);
    } catch (e) {
      setErrorBySession((prev) => ({ ...prev, [targetSession.id]: String(e) }));
    }
  };

  const handleSide = async (prompt: string) => {
    if (!activeSession || busyBySession[activeSession.id]) return;
    try {
      const ack = await api.side(activeSession.id, prompt);
      applyAck(ack);
    } catch (e) {
      setErrorBySession((prev) => ({ ...prev, [activeSession.id]: String(e) }));
    }
  };

  const handleRetry = async (sessionId: string) => {
    if (!sessionId || busyBySession[sessionId]) return;
    try {
      const ack = await api.retryLastTurn(sessionId);
      applyAck(ack);
    } catch (e) {
      setErrorBySession((prev) => ({ ...prev, [sessionId]: String(e) }));
    }
  };

  const handleUndoFork = async (forkId: string) => {
    try {
      const res = await api.undoFork(forkId);
      setSessions((prev) =>
        prev.map((s) => {
          if (s.id === res.parentSession.id) return res.parentSession;
          if (s.id === res.forkSession.id) return res.forkSession;
          return s;
        }),
      );
      setActiveId(res.parentSession.id);
    } catch (e) {
      setErrorBySession((prev) => ({ ...prev, [activeId]: String(e) }));
    }
  };

  const handleGrade = async (
    slug: string | undefined,
    quality: 'again' | 'good' | 'easy',
    score: number,
    of: number,
    messageId: string,
  ) => {
    if (!slug || !activeSession) return;
    try {
      await api.gradeLesson(slug, quality, score, of, activeSession.id);
      setSessions((prev) =>
        prev.map((s) =>
          s.id === activeSession.id
            ? {
                ...s,
                messages: s.messages.map((msg) =>
                  msg.id === messageId && msg.review
                    ? { ...msg, review: { ...msg.review, quality } }
                    : msg,
                ),
              }
            : s,
        ),
      );
      await refreshLessons();
      setStatsBySession((prev) => ({ ...prev, [activeId]: `Graded: ${quality}` }));
    } catch (e) {
      setErrorBySession((prev) => ({ ...prev, [activeId]: String(e) }));
    }
  };

  const handleReviewLesson = async (lesson: Lesson) => {
    try {
      const ack = await api.reviewLesson(lesson.slug);
      applyAck(ack);
      if (isNarrow) setSidebarOpen(false);
    } catch (e) {
      setErrorBySession((prev) => ({ ...prev, [activeId || 'global']: String(e) }));
    }
  };

  const handleResumeLesson = async (lesson: Lesson) => {
    try {
      const ack = await api.resumeLesson(lesson.slug);
      applyAck(ack);
      if (isNarrow) setSidebarOpen(false);
    } catch (e) {
      setErrorBySession((prev) => ({ ...prev, [activeId || 'global']: String(e) }));
    }
  };

  const handlePickLessonsDir = async () => {
    try {
      const chosen = await api.pickLessonsDir();
      if (chosen) {
        setSettings((prev) => ({ ...prev, lessonsDir: chosen }));
        await refreshLessons();
      }
    } catch (e) {
      setErrorBySession((prev) => ({ ...prev, [activeId || 'global']: String(e) }));
    }
  };

  const handleRestartBackend = async () => {
    try {
      await api.restartBackend();
      await loadAgents();
      await loadModels(settingsRef.current.agent);
      setEngineMode('acp');
      setStatsBySession((prev) => ({ ...prev, [activeId]: 'Backend restarted' }));
    } catch (e) {
      setErrorBySession((prev) => ({ ...prev, [activeId || 'global']: String(e) }));
    }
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
  const currentAgentInfo = agents.find((a) => a.id === settings.agent);
  const activeModelLabel =
    models.find((m) => m.id === settings.model)?.name ||
    settings.model ||
    (currentAgentInfo ? `${currentAgentInfo.name} Default` : 'Default model');
  const canQuizOrSave = !activeBusy && !!activeSession && activeSession.messages.length > 0;

  // Dynamically fit top-bar options into available header width; overflow items move into the three-dots menu.
  useLayoutEffect(() => {
    const computeVisible = () => {
      const header = headerRef.current;
      const measure = measureItemsRef.current;
      if (!header || !measure) return;

      const headerWidth = header.clientWidth;
      const leftWidth = Math.min(leftHeaderRef.current?.scrollWidth || 120, 155);
      const fixedRightWidth = 176; // Pin + '+' button + divider + window chrome + gaps/padding
      const overflowBtnWidth = 28;
      const available = headerWidth - leftWidth - fixedRightWidth;

      const children = Array.from(measure.children) as HTMLElement[];
      let used = 0;
      let count = 0;
      for (let i = 0; i < children.length; i++) {
        const w = children[i].offsetWidth + 2;
        const hasMoreAfter = i < children.length - 1;
        const limit = hasMoreAfter ? available - overflowBtnWidth : available;
        if (used + w <= limit) {
          used += w;
          count += 1;
        } else {
          break;
        }
      }
      setVisibleTopCount(count);
    };

    computeVisible();
    const ro = new ResizeObserver(computeVisible);
    if (headerRef.current) ro.observe(headerRef.current);
    return () => ro.disconnect();
  }, [activeModelLabel, settings.ghostMode, settings.replyLength, settings.fontScale, isNarrow, activeProf?.name]);

  const visibleTopItems = TOP_BAR_ITEMS.slice(0, visibleTopCount);
  const overflowTopItems = TOP_BAR_ITEMS.slice(visibleTopCount);

  const renderTopBarItem = (id: TopBarItemId, forMeasure = false) => {
    switch (id) {
      case 'quiz':
        return (
          <button
            key={id}
            type="button"
            onClick={() => handleSend('', 'Quiz')}
            disabled={!canQuizOrSave}
            className="p-1.5 rounded hover:opacity-75 disabled:opacity-35 shrink-0"
            title="Quiz me on this session"
          >
            <GraduationCap size={13} />
          </button>
        );
      case 'save':
        return (
          <button
            key={id}
            type="button"
            onClick={() => handleSend('Save this lesson.', 'save')}
            disabled={!canQuizOrSave}
            className="p-1.5 rounded hover:opacity-75 disabled:opacity-35 shrink-0"
            title="Save lesson"
          >
            <Save size={13} />
          </button>
        );
      case 'ghost':
        return (
          <div key={id} className="relative shrink-0" ref={forMeasure ? undefined : ghostPopoverRef}>
            <button
              type="button"
              onClick={() => {
                setMenuOpen(false);
                setLenPopoverOpen(false);
                setGhostPopoverOpen((o) => !o);
              }}
              className="flex items-center gap-1 px-1.5 py-1 rounded hover:opacity-80 text-[10px] font-medium"
              style={{
                background: settings.ghostMode ? 'rgba(217, 119, 6, 0.14)' : 'transparent',
                color: settings.ghostMode ? '#f59e0b' : 'inherit',
              }}
              title={`Ghost Mode: ${settings.ghostMode ? 'ON' : 'OFF'} (click for opacity slider)`}
              aria-expanded={!forMeasure && ghostPopoverOpen}
            >
              <Ghost size={12} />
              <span>{settings.ghostMode ? 'ON' : 'OFF'}</span>
            </button>
            {!forMeasure && ghostPopoverOpen && (
              <div
                className="absolute right-0 top-full mt-1 w-52 rounded-lg border shadow-xl p-2.5 z-50 text-xs space-y-2"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              >
                <div className="flex items-center justify-between">
                  <span className="font-medium flex items-center gap-1.5">
                    <Ghost size={12} /> Ghost Mode
                  </span>
                  <button
                    type="button"
                    onClick={() => updateSettings({ ...settings, ghostMode: !settings.ghostMode }, true)}
                    className="px-2 py-0.5 rounded border text-[10px] font-mono"
                    style={{
                      background: settings.ghostMode ? 'rgba(217, 119, 6, 0.16)' : 'var(--bg-muted)',
                      borderColor: settings.ghostMode ? '#d97706' : 'var(--border-main)',
                      color: settings.ghostMode ? '#f59e0b' : 'var(--text-muted)',
                    }}
                  >
                    {settings.ghostMode ? 'ON' : 'OFF'}
                  </button>
                </div>
                <div className="space-y-1">
                  <div className="flex items-center justify-between text-[10px]" style={{ color: 'var(--text-muted)' }}>
                    <span>Idle opacity</span>
                    <span className="font-mono">{Math.round(settings.ghostOpacity * 100)}%</span>
                  </div>
                  <input
                    type="range"
                    min={5}
                    max={100}
                    step={1}
                    value={Math.round(settings.ghostOpacity * 100)}
                    onChange={(e) =>
                      updateSettings({ ...settings, ghostOpacity: Number(e.target.value) / 100 })
                    }
                    className="w-full prof-slider"
                  />
                </div>
              </div>
            )}
          </div>
        );
      case 'len':
        return (
          <div key={id} className="relative shrink-0" ref={forMeasure ? undefined : lenPopoverRef}>
            <button
              type="button"
              onClick={() => {
                setMenuOpen(false);
                setGhostPopoverOpen(false);
                setLenPopoverOpen((o) => !o);
              }}
              className="flex items-center gap-1 px-1.5 py-1 rounded hover:opacity-80 text-[10px] font-medium"
              title={`Reply length: ${LENGTH_SHORT[settings.replyLength || 3]} (click to adjust)`}
              aria-expanded={!forMeasure && lenPopoverOpen}
            >
              <AlignLeft size={12} />
              <span>{LENGTH_SHORT[settings.replyLength || 3]}</span>
            </button>
            {!forMeasure && lenPopoverOpen && (
              <div
                className="absolute right-0 top-full mt-1 w-52 rounded-lg border shadow-xl p-2.5 z-50 text-xs space-y-2"
                style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
              >
                <div className="flex items-center justify-between">
                  <span className="font-medium">Reply Length</span>
                  <span className="text-[11px] font-medium" style={{ color: 'var(--accent)' }}>
                    {LENGTH_SHORT[settings.replyLength || 3]}
                  </span>
                </div>
                <input
                  type="range"
                  min={1}
                  max={5}
                  step={1}
                  value={settings.replyLength || 3}
                  onChange={(e) =>
                    updateSettings({ ...settings, replyLength: Number(e.target.value) })
                  }
                  className="w-full prof-slider"
                />
              </div>
            )}
          </div>
        );
      case 'model':
        return (
          <button
            key={id}
            type="button"
            onClick={() => {
              loadAgents();
              setSettingsOpen(true);
            }}
            className="flex items-center gap-1 px-1.5 py-1 rounded border truncate max-w-[115px] hover:opacity-85 text-[10px] shrink-0"
            style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)', color: 'var(--text-main)' }}
            title={`Active model: ${activeModelLabel} (click to change)`}
          >
            <Cpu size={10} className="shrink-0" style={{ color: 'var(--accent)' }} />
            <span className="truncate">{activeModelLabel}</span>
          </button>
        );
      case 'dock':
        return (
          <button
            key={id}
            type="button"
            onClick={() => {
              const nextSide = settings.dockSide === 'right' ? 'left' : 'right';
              updateSettings({ ...settings, dockSide: nextSide }, true);
              api.dockWindow(nextSide);
            }}
            className="p-1.5 rounded hover:opacity-75 shrink-0"
            title={`Docked ${settings.dockSide} — click to snap to opposite edge`}
          >
            {settings.dockSide === 'right' ? <ArrowLeftToLine size={13} /> : <ArrowRightToLine size={13} />}
          </button>
        );
      case 'theme':
        return (
          <button
            key={id}
            type="button"
            onClick={cycleTheme}
            className="p-1.5 rounded hover:opacity-75 shrink-0"
            title={`Theme: ${settings.theme} (click to cycle)`}
          >
            {themeIcon()}
          </button>
        );
      case 'settings':
        return (
          <button
            key={id}
            type="button"
            onClick={() => {
              loadAgents();
              setSettingsOpen(true);
            }}
            className="p-1.5 rounded hover:opacity-75 shrink-0"
            title="Open Settings"
          >
            <SlidersHorizontal size={13} />
          </button>
        );
    }
  };

  const renderOverflowMenuItem = (id: TopBarItemId) => {
    switch (id) {
      case 'quiz':
        return (
          <button
            key={id}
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
        );
      case 'save':
        return (
          <button
            key={id}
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
        );
      case 'ghost':
        return (
          <div key={id} className="px-3 py-1.5 space-y-1.5 border-y my-0.5" style={{ borderColor: 'var(--border-main)' }}>
            <button
              type="button"
              onClick={() => updateSettings({ ...settings, ghostMode: !settings.ghostMode }, true)}
              className="w-full flex items-center justify-between hover:opacity-80 text-left"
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
            <div className="flex items-center gap-2 text-[10px]" style={{ color: 'var(--text-muted)' }}>
              <span className="shrink-0">Idle</span>
              <input
                type="range"
                min={5}
                max={100}
                step={1}
                value={Math.round(settings.ghostOpacity * 100)}
                onChange={(e) =>
                  updateSettings({ ...settings, ghostOpacity: Number(e.target.value) / 100 })
                }
                className="flex-1 prof-slider"
              />
              <span className="font-mono w-7 text-right">{Math.round(settings.ghostOpacity * 100)}%</span>
            </div>
          </div>
        );
      case 'len':
        return (
          <div key={id} className="px-3 py-1.5 space-y-1">
            <div className="flex items-center justify-between text-[11px]">
              <span className="flex items-center gap-2">
                <AlignLeft size={13} /> Length
              </span>
              <span className="text-[10px] font-medium" style={{ color: 'var(--accent)' }}>
                {LENGTH_SHORT[settings.replyLength || 3]}
              </span>
            </div>
            <input
              type="range"
              min={1}
              max={5}
              step={1}
              value={settings.replyLength || 3}
              onChange={(e) =>
                updateSettings({ ...settings, replyLength: Number(e.target.value) })
              }
              className="w-full prof-slider"
            />
          </div>
        );
      case 'model':
        return (
          <button
            key={id}
            type="button"
            onClick={() => {
              setMenuOpen(false);
              loadAgents();
              setSettingsOpen(true);
            }}
            className="w-full flex items-center justify-between gap-2 px-3 py-1.5 hover:opacity-80 text-left"
          >
            <span className="flex items-center gap-2 shrink-0">
              <Cpu size={13} style={{ color: 'var(--accent)' }} /> Model
            </span>
            <span className="text-[10px] truncate" style={{ color: 'var(--text-muted)' }}>
              {activeModelLabel}
            </span>
          </button>
        );
      case 'dock':
        return (
          <button
            key={id}
            type="button"
            onClick={() => {
              const nextSide = settings.dockSide === 'right' ? 'left' : 'right';
              updateSettings({ ...settings, dockSide: nextSide }, true);
              api.dockWindow(nextSide);
              setMenuOpen(false);
            }}
            className="w-full flex items-center justify-between px-3 py-1.5 hover:opacity-80 text-left"
          >
            <span className="flex items-center gap-2">
              {settings.dockSide === 'right' ? <ArrowLeftToLine size={13} /> : <ArrowRightToLine size={13} />}
              Snap {settings.dockSide === 'right' ? 'Left' : 'Right'}
            </span>
          </button>
        );
      case 'theme':
        return (
          <button
            key={id}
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
        );
      case 'settings':
        return (
          <button
            key={id}
            type="button"
            onClick={() => {
              setMenuOpen(false);
              loadAgents();
              setSettingsOpen(true);
            }}
            className="w-full flex items-center gap-2 px-3 py-1.5 hover:opacity-80 text-left font-medium border-t mt-0.5 pt-1.5"
            style={{ borderColor: 'var(--border-main)' }}
          >
            <SlidersHorizontal size={13} /> Settings...
          </button>
        );
    }
  };

  return (
    <div
      className="flex flex-col h-screen overflow-hidden border"
      style={{ borderColor: 'var(--border-main)' }}
      onMouseEnter={handlePointerEnter}
      onMouseLeave={handlePointerLeave}
    >
      {/* Row 1: Slim Frameless Title / Dynamic Utility Bar */}
      <header
        ref={headerRef}
        className="drag-region relative flex items-center justify-between gap-2 px-2 py-1 border-b shrink-0"
        style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--border-main)' }}
      >
        {/* Hidden measurement strip for dynamic overflow calculation */}
        <div
          ref={measureItemsRef}
          aria-hidden="true"
          className="absolute invisible pointer-events-none flex items-center gap-0.5 whitespace-nowrap"
        >
          {TOP_BAR_ITEMS.map((id) => renderTopBarItem(id, true))}
        </div>

        <div ref={leftHeaderRef} className="no-drag flex items-center gap-1.5 min-w-0">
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

        {/* Right Utilities + Pin + Overflow + New Session + Window Chrome */}
        <div className="no-drag flex items-center gap-0.5 shrink-0">
          {visibleTopItems.map((id) => renderTopBarItem(id))}

          <button
            type="button"
            onClick={() => updateSettings({ ...settings, alwaysOnTop: !settings.alwaysOnTop }, true)}
            className="p-1.5 rounded hover:opacity-75 shrink-0"
            style={{ color: settings.alwaysOnTop ? '#d97706' : 'inherit' }}
            title={`Always on Top: ${settings.alwaysOnTop ? 'ON' : 'OFF'}`}
          >
            <Pin size={13} />
          </button>

          {overflowTopItems.length > 0 && (
            <div className="relative" ref={menuRef}>
              <button
                type="button"
                onClick={() => {
                  setGhostPopoverOpen(false);
                  setLenPopoverOpen(false);
                  setMenuOpen((o) => !o);
                }}
                className="p-1.5 rounded hover:opacity-75"
                title="More options & settings"
                aria-expanded={menuOpen}
              >
                <MoreVertical size={14} />
              </button>

              {menuOpen && (
                <div
                  className="absolute right-0 top-full mt-1 w-52 rounded-lg border shadow-xl py-1 z-50 text-xs"
                  style={{ background: 'var(--bg-card)', borderColor: 'var(--border-main)' }}
                >
                  {overflowTopItems.map((id) => renderOverflowMenuItem(id))}
                </div>
              )}
            </div>
          )}

          <button
            type="button"
            onClick={handleNewTab}
            className="p-1.5 rounded hover:opacity-75 shrink-0"
            title="New session"
          >
            <Plus size={14} />
          </button>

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
      </div>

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
              busyBySession={busyBySession}
              profs={profs}
              lessons={lessons}
              onSelectSession={(id) => {
                setActiveId(id);
                if (isNarrow) setSidebarOpen(false);
              }}
              onArchiveSession={handleArchive}
              onReviewLesson={handleReviewLesson}
              onResumeLesson={handleResumeLesson}
              onOpenFolder={() => api.openLessonsFolder()}
              onOpenIndex={() => api.openIndexFile()}
            />
          </div>
        )}

        <main className="flex-1 flex flex-col min-w-0">
          {/* Session Tags & Fork Banner */}
          {(activeSession?.routeFrom || (activeSession?.tags && activeSession.tags.length > 0)) && (
            <div
              className="px-4 py-1 border-b text-[10px] flex items-center justify-between gap-2"
              style={{ borderColor: 'var(--border-main)', color: 'var(--text-muted)' }}
            >
              {activeSession.routeFrom ? (
                <button
                  type="button"
                  onClick={() => handleUndoFork(activeSession.id)}
                  className="inline-flex items-center gap-1 hover:opacity-80 underline"
                  style={{ color: '#a78bfa' }}
                >
                  <Undo2 size={10} /> Undo fork (move back to parent)
                </button>
              ) : (
                <span />
              )}
              {activeSession.tags && activeSession.tags.length > 0 && (
                <span>{activeSession.tags.map((t) => `#${t}`).join(' ')}</span>
              )}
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
              const isStreamingThis =
                activeBusy && activeStream && activeStream.messageId === m.id;
              const streamView = isStreamingThis
                ? sanitizeStreamingDisplay(activeStream.body, true)
                : null;
              const pinnedCorrections =
                m.role === 'user'
                  ? nextMsg?.corrections ||
                    (activeBusy && activeStream && nextMsg?.id === activeStream.messageId
                      ? streamView?.corrections
                      : undefined)
                  : undefined;

              if (m.role === 'note') {
                return (
                  <div
                    key={m.id}
                    className="flex items-center justify-between gap-2 px-3 py-1.5 rounded-lg border text-[11px]"
                    style={{
                      background: 'var(--bg-sidebar)',
                      borderColor: 'var(--border-main)',
                      color: 'var(--text-muted)',
                    }}
                  >
                    <span className="truncate">{m.content}</span>
                    {m.forkId && (
                      <button
                        type="button"
                        onClick={() => handleUndoFork(m.forkId!)}
                        className="inline-flex items-center gap-1 shrink-0 underline hover:opacity-80"
                      >
                        <Undo2 size={10} /> Undo
                      </button>
                    )}
                  </div>
                );
              }

              const toolsToShow = isStreamingThis ? activeStream.tools : m.tools;
              const thoughtToShow = isStreamingThis ? activeStream.thought : m.thought;
              const bodyToShow = isStreamingThis ? streamView?.display || '' : m.content;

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
                      {thoughtToShow && (
                        <details className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                          <summary className="cursor-pointer select-none opacity-75 hover:opacity-100">
                            Thinking notes
                          </summary>
                          <div className="mt-1 whitespace-pre-wrap opacity-80 border-l pl-2" style={{ borderColor: 'var(--border-main)' }}>
                            {thoughtToShow}
                          </div>
                        </details>
                      )}

                      {toolsToShow && toolsToShow.length > 0 && (
                        <div className="flex flex-wrap gap-1">
                          {toolsToShow.map((tc, ti) => {
                            const blocked = tc.verdict?.startsWith('blocked');
                            return (
                              <span
                                key={tc.id || ti}
                                className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full border text-[10px]"
                                style={{
                                  borderColor: blocked ? 'rgba(220, 38, 38, 0.5)' : 'var(--border-main)',
                                  background: blocked ? 'rgba(220, 38, 38, 0.1)' : 'var(--bg-muted)',
                                  color: blocked ? '#f87171' : 'var(--text-muted)',
                                }}
                                title={tc.title || tc.kind}
                              >
                                {blocked ? <ShieldAlert size={10} /> : <Wrench size={10} />}
                                <span className="truncate max-w-[180px]">{tc.title || tc.kind}</span>
                                {tc.verdict && <span>· {tc.verdict}</span>}
                              </span>
                            );
                          })}
                        </div>
                      )}

                      {bodyToShow ? (
                        <MarkdownView content={bodyToShow} dark={settings.theme !== 'light'} />
                      ) : isStreamingThis ? (
                        <span className="text-xs flex items-center gap-2" style={{ color: 'var(--text-muted)' }}>
                          <span className="w-2 h-2 rounded-full bg-amber-500 animate-pulse" />
                          <span>{activeProf?.name || 'Prof'} is thinking...</span>
                        </span>
                      ) : null}

                      {isStreamingThis && streamView?.writingLesson && (
                        <div className="text-xs italic" style={{ color: '#f59e0b' }}>
                          📜 writing lesson note...
                        </div>
                      )}

                      {isStreamingThis && (
                        <div className="flex items-center justify-end">
                          <button
                            type="button"
                            onClick={() => handleStop(activeSession.id)}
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

                      {m.error && (
                        <div className="flex items-center justify-between gap-2 text-xs text-red-400 border border-red-500/40 bg-red-500/10 rounded-lg px-2.5 py-1.5">
                          <span className="truncate">{m.error}</span>
                          <button
                            type="button"
                            onClick={() => handleRetry(activeSession.id)}
                            className="inline-flex items-center gap-1 px-2 py-0.5 rounded border border-red-400/50 hover:opacity-85 shrink-0"
                          >
                            <RotateCcw size={10} /> Retry
                          </button>
                        </div>
                      )}

                      {m.review && (
                        <div className="flex flex-wrap items-center gap-2">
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
                          {activeSession.lessonSlug && (
                            <div className="inline-flex items-center gap-1 text-[10px]">
                              {(['again', 'good', 'easy'] as const).map((q) => {
                                const selected = m.review?.quality === q;
                                return (
                                  <button
                                    key={q}
                                    type="button"
                                    onClick={() =>
                                      handleGrade(
                                        activeSession.lessonSlug,
                                        q,
                                        m.review!.score,
                                        m.review!.of,
                                        m.id,
                                      )
                                    }
                                    className="px-2 py-0.5 rounded border capitalize hover:opacity-85"
                                    title={selected ? 'Current grade' : `Override grade to ${q}`}
                                    style={{
                                      borderColor: selected ? '#d97706' : 'var(--border-main)',
                                      background: selected
                                        ? 'rgba(217,119,6,0.18)'
                                        : 'var(--bg-muted)',
                                      fontWeight: selected ? 600 : 400,
                                    }}
                                  >
                                    {q}
                                    {!selected && m.review?.quality ? ' (override)' : ''}
                                  </button>
                                );
                              })}
                            </div>
                          )}
                        </div>
                      )}
                    </div>
                  )}
                </div>
              );
            })}

            {activeError && (
              <div className="text-xs text-red-400 border border-red-500/40 bg-red-500/10 rounded-lg px-3 py-2">
                {activeError}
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
            canAside={!!activeSession && activeSession.messages.length > 0}
            onChangeProf={(id) => setSelectedProfId(id)}
            onSend={handleSend}
            onSide={handleSide}
            onExplainClipboard={() => api.readClipboardExplain()}
            onStop={() => handleStop(activeId)}
            busy={activeBusy}
            engineMode={engineMode}
            agentId={settings.agent}
            agentName={activeAgentName || currentAgentInfo?.name}
            lastStats={
              activeStream?.tokensUsed && activeStream?.contextSize
                ? `${activeStream.tokensUsed}/${activeStream.contextSize} ctx`
                : activeStats
            }
          />
        </main>
      </div>

      {settingsOpen && (
        <SettingsModal
          settings={settings}
          agents={agents}
          models={models}
          profs={profs}
          loadingModels={loadingModels}
          onRefreshModels={() => loadModels(settings.agent)}
          onChange={(next) => updateSettings(next, true)}
          onDockNow={(side) => api.dockWindow(side)}
          onOpenProfsFile={() => api.openProfsFile()}
          onOpenAgentsFile={() => api.openAgentsFile()}
          onOpenLessonsFolder={() => api.openLessonsFolder()}
          onPickLessonsDir={handlePickLessonsDir}
          onRestartBackend={handleRestartBackend}
          onClose={() => setSettingsOpen(false)}
        />
      )}
    </div>
  );
}

export default App;
