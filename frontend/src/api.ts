import type {
  AgentInfo,
  AskAck,
  AskRequest,
  Lesson,
  ModelInfo,
  Prof,
  Review,
  Session,
  Settings,
  UndoForkResult,
} from './types';

function getApp(): any {
  return (window as any)?.go?.main?.App;
}

export const api = {
  listProfs: (): Promise<Prof[]> => getApp().ListProfs(),
  openProfsFile: (): Promise<void> => getApp().OpenProfsFile(),
  listAgents: (): Promise<AgentInfo[]> => getApp().ListAgents(),
  openAgentsFile: (): Promise<void> => getApp().OpenAgentsFile(),
  listModels: (): Promise<ModelInfo[]> => getApp().ListModels(),
  listModelsForAgent: (agentId: string): Promise<ModelInfo[]> =>
    getApp().ListModelsForAgent(agentId),
  listSessions: (): Promise<Session[]> => getApp().ListSessions(),
  createSession: (title: string, profId: string): Promise<Session> =>
    getApp().CreateSession(title, profId),
  archiveSession: (id: string, archived: boolean): Promise<void> =>
    getApp().ArchiveSession(id, archived),
  listLessons: (): Promise<Lesson[]> => getApp().ListLessons(),
  readLesson: (slug: string): Promise<string> => getApp().ReadLesson(slug),
  gradeLesson: (slug: string, quality: string, score: number, of: number, sessionId: string): Promise<Review> =>
    getApp().GradeLesson(slug, quality, score, of, sessionId),
  reviewLesson: (slug: string): Promise<AskAck> => getApp().ReviewLesson(slug),
  resumeLesson: (slug: string): Promise<AskAck> => getApp().ResumeLesson(slug),
  openLessonsFolder: (): Promise<void> => getApp().OpenLessonsFolder(),
  openIndexFile: (): Promise<void> => getApp().OpenIndexFile(),
  pickLessonsDir: (): Promise<string> => getApp().PickLessonsDir(),
  restartBackend: (): Promise<void> => getApp().RestartBackend(),
  readClipboardExplain: (): Promise<string> => getApp().ReadClipboardExplain(),
  toggleAlwaysOnTop: (pinned: boolean): Promise<void> =>
    getApp().ToggleAlwaysOnTop(pinned),
  setWindowOpacity: (alpha: number): Promise<void> =>
    getApp().SetWindowOpacity(alpha),
  dockWindow: (side: 'left' | 'right'): Promise<void> =>
    getApp().DockWindow(side),
  minimizeWindow: (): Promise<void> => getApp().MinimizeWindow(),
  toggleMaximizeWindow: (): Promise<void> => getApp().ToggleMaximizeWindow(),
  closeWindow: (): Promise<void> => getApp().CloseWindow(),
  getSettings: (): Promise<Settings> => getApp().GetSettings(),
  saveSettings: (s: Settings): Promise<void> => getApp().SaveSettings(s),
  getHotkeyStatus: (): Promise<{ hotkey: string; active: boolean; mode: string; error?: string }> =>
    getApp().GetHotkeyStatus(),
  ask: (req: AskRequest): Promise<AskAck> => getApp().Ask(req),
  side: (sessionId: string, prompt: string): Promise<AskAck> =>
    getApp().Side(sessionId, prompt),
  retryLastTurn: (sessionId: string): Promise<AskAck> =>
    getApp().RetryLastTurn(sessionId),
  stopAsk: (sessionId: string): Promise<void> => getApp().StopAsk(sessionId),
  undoFork: (forkId: string): Promise<UndoForkResult> => getApp().UndoFork(forkId),
};
