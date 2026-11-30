import type {
  AskRequest,
  AskResponse,
  Lesson,
  ModelInfo,
  Prof,
  Session,
  Settings,
} from './types';

function getApp(): any {
  return (window as any)?.go?.main?.App;
}

export const api = {
  listProfs: (): Promise<Prof[]> => getApp().ListProfs(),
  openProfsFile: (): Promise<void> => getApp().OpenProfsFile(),
  listModels: (): Promise<ModelInfo[]> => getApp().ListModels(),
  listSessions: (): Promise<Session[]> => getApp().ListSessions(),
  createSession: (title: string, profId: string): Promise<Session> =>
    getApp().CreateSession(title, profId),
  archiveSession: (id: string, archived: boolean): Promise<void> =>
    getApp().ArchiveSession(id, archived),
  listLessons: (): Promise<Lesson[]> => getApp().ListLessons(),
  readLesson: (slug: string): Promise<string> => getApp().ReadLesson(slug),
  openLessonsFolder: (): Promise<void> => getApp().OpenLessonsFolder(),
  openIndexFile: (): Promise<void> => getApp().OpenIndexFile(),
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
  ask: (req: AskRequest): Promise<AskResponse> => getApp().Ask(req),
  stopAsk: (): Promise<void> => getApp().StopAsk(),
};
