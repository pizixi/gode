package app

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"time"

	"gode/internal/diag"
	"gode/internal/projects"
)

var restoreLog = diag.L("editor.restore")

const (
	pRestore         = "general.restore"
	sessionsFile     = "project-sessions.json"
	legacyStateFile  = "last-editor.json"
	standaloneKey    = "standalone"
	sessionCheck     = 1500 * time.Millisecond
	sessionSaveRetry = 15 * time.Second
)

type sessionsDisk struct {
	Last     string                    `json:"last"`
	Projects map[string]projectRuntime `json:"projects"`
}

type projectSessions struct {
	disk        sessionsDisk
	writer      sessionWriter
	rev, saved  uint64
	busy        bool
	standalone  bool
	lastChecked time.Time
	retryAt     time.Time
}

type sessionWriter struct {
	mu   sync.Mutex
	path string
	rev  uint64
}

func runtimeKey(project, workspace string) string {
	if workspace != "" {
		return "workspace:" + workspace
	}
	if project != "" {
		project = projects.Clean(project)
		if runtime.GOOS == "windows" {
			project = strings.ToLower(project)
		}
		return "folder:" + project
	}
	return standaloneKey
}

func (a *App) runtimeKey() string { return runtimeKey(a.proj, a.activeWsID()) }

// RestoreEnabled 报告主窗口是否保存和恢复项目会话。
func (a *App) RestoreEnabled() bool {
	return a != nil && !a.secondary && !a.runDemo && a.prefs != nil && a.prefs.Bool(pRestore, true)
}

func (a *App) loadProjectSessions(home string) {
	if home == "" || a.runDemo || a.secondary {
		return
	}
	defer diag.SpanSlow("editor", "读取项目会话", 100*time.Millisecond)()
	sessions := &a.sessions
	path := filepath.Join(home, sessionsFile)
	sessions.writer.path = path
	a.drafts.writer.path = filepath.Join(home, draftsFile)
	data, err := os.ReadFile(path)
	if err == nil {
		if err = json.Unmarshal(data, &sessions.disk); err == nil {
			return
		}
		restoreLog.Warn("项目会话损坏", "err", err)
		sessions.disk = sessionsDisk{}
		if err = os.Rename(path, path+".bad-"+time.Now().Format("20060102-150405")); err != nil {
			restoreLog.Warn("无法备份损坏的项目会话，本次不会覆盖", "err", err)
			sessions.writer.path = ""
		}
		return
	}
	if !os.IsNotExist(err) {
		restoreLog.Warn("读取项目会话失败，本次不会覆盖", "err", err)
		sessions.writer.path = ""
		return
	}
	if st, ok := a.readLegacyRuntime(home); ok {
		key := runtimeKey(st.Project, st.Workspace)
		sessions.disk = sessionsDisk{Last: key, Projects: map[string]projectRuntime{key: st}}
		sessions.rev++
	}
}

// ApplySavedRuntime 启动时打开上次的目录或工作区。失效的工作区不套用给单目录。
func (a *App) ApplySavedRuntime() bool {
	if !a.RestoreEnabled() {
		return false
	}
	st, ok := a.sessions.disk.Projects[a.sessions.disk.Last]
	if !ok {
		return false
	}
	if st.Workspace != "" {
		workspace, exists := a.registry().Workspace(st.Workspace)
		if !exists {
			return false
		}
		for _, folder := range workspace.Folders {
			if info, err := os.Stat(folder.Path); err == nil && info.IsDir() {
				return a.activateWorkspace(workspace)
			}
		}
		return false
	}
	if st.Project != "" {
		if info, err := os.Stat(st.Project); err != nil || !info.IsDir() {
			return false
		}
		a.SetProject(st.Project)
		return a.proj != ""
	}
	a.sessions.standalone = true
	a.applyProjectRuntime(st)
	return true
}

func (a *App) rememberProjectRuntime() {
	if !a.RestoreEnabled() {
		return
	}
	a.rememberRuntime(a.captureRuntime())
}

func (a *App) rememberRuntime(state projectRuntime) {
	sessions := &a.sessions
	key := runtimeKey(state.Project, state.Workspace)
	if key == standaloneKey {
		sessions.standalone = true
	}
	previous, exists := sessions.disk.Projects[key]
	if !exists || !reflect.DeepEqual(state, previous) {
		if sessions.disk.Projects == nil {
			sessions.disk.Projects = map[string]projectRuntime{}
		}
		sessions.disk.Projects[key] = state
		sessions.rev++
	}
	if sessions.disk.Last != key {
		sessions.disk.Last = key
		sessions.rev++
	}
}

func (a *App) rememberLeavingProject() {
	a.discardProjectDrafts()
	if a.RestoreEnabled() && (a.proj != "" || a.ws != nil || len(a.ide.tabs) != 0 || len(a.ide.tabs2) != 0 || a.sessions.standalone) {
		a.rememberRuntime(a.captureRuntimeKeeping(nil))
	}
}

func (a *App) restoreProjectSession() {
	if a.runDemo {
		return
	}
	a.applyProjectLayout(projectLayout{})
	if a.RestoreEnabled() {
		if st, ok := a.sessions.disk.Projects[a.runtimeKey()]; ok {
			a.applyProjectRuntime(st)
		}
		a.rememberProjectRuntime()
		a.queueSessionWrite()
	}
}

func (a *App) autoPersist() {
	if a.sessions.writer.path == "" || !a.RestoreEnabled() {
		return
	}
	now := a.now()
	if now.Sub(a.sessions.lastChecked) < sessionCheck {
		return
	}
	a.sessions.lastChecked = now
	a.rememberProjectRuntime()
	a.queueSessionWrite()
}

func (a *App) queueSessionWrite() {
	sessions := &a.sessions
	if sessions.writer.path == "" || sessions.busy || sessions.saved == sessions.rev || a.now().Before(sessions.retryAt) || !a.RestoreEnabled() ||
		a.pd.exitDraft != nil && a.pd.open {
		return
	}
	rev, disk := sessions.rev, sessions.disk
	disk.Projects = maps.Clone(disk.Projects)
	sessions.busy = true
	a.bg("保存项目会话", func() func() {
		err := sessions.writer.write(rev, disk)
		return func() {
			sessions.busy = false
			if err != nil {
				if sessions.retryAt.IsZero() {
					a.sessionSaveWarning()
				}
				sessions.retryAt = a.now().Add(sessionSaveRetry)
				return
			}
			sessions.saved, sessions.retryAt = max(sessions.saved, rev), time.Time{}
			a.queueSessionWrite()
		}
	})
}

func (a *App) sessionSaveWarning() {
	a.noticeWarn("项目会话未保存", "请检查应用数据目录是否可写。", []noticeAction{{label: "重试保存", run: func() {
		a.sessions.retryAt = time.Time{}
		a.rememberProjectRuntime()
		a.queueSessionWrite()
	}}})
}

// SaveRuntimeState 在窗口退出前保存最后的快照。版本较旧的后台写入不能覆盖它。
func (a *App) SaveRuntimeState() {
	if !a.RestoreEnabled() || a.sessions.writer.path == "" {
		return
	}
	a.rememberProjectRuntime()
	sessions := &a.sessions
	if err := sessions.writer.write(sessions.rev, sessions.disk); err == nil {
		sessions.saved = sessions.rev
	}
	a.finishDrafts()
}

func (writer *sessionWriter) write(rev uint64, disk sessionsDisk) (err error) {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	if rev <= writer.rev {
		return nil
	}
	defer diag.SpanSlow("editor", "保存项目会话", 100*time.Millisecond)()
	defer func() {
		if err != nil {
			restoreLog.Warn("保存项目会话失败", "err", err)
		}
	}()
	data, err := json.Marshal(disk)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(writer.path), 0o700); err != nil {
		return err
	}
	tmp := writer.path + ".tmp"
	defer os.Remove(tmp)
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, writer.path); err != nil {
		return err
	}
	writer.rev = rev
	return nil
}
