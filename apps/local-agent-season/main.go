package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	win "golang.org/x/sys/windows"
	"log/slog"
	"os"
	"path/filepath"
	"robot/apps/local-agent-season/internal/agent"
	"robot/apps/local-agent-season/internal/feishunotify"
	"robot/apps/local-agent-season/internal/netdebug"
	"robot/apps/local-agent-season/internal/orderalarm"
	"robot/apps/local-agent-season/internal/protocols"
	"robot/apps/local-agent-season/internal/store"
	"robot/apps/local-agent-season/internal/tasks"
	"robot/apps/local-agent-season/internal/trust"
	"strings"
	"sync"
	"time"
)

//go:embed all:frontend/dist
var assets embed.FS

type App struct {
	clientLogs *tasks.RuntimeLogs
	logger     *slog.Logger
	service    *agent.Service
	mu         sync.Mutex
	ctx        context.Context
	closing    bool
	allowClose bool
}

func (a *App) startup(ctx context.Context) { a.mu.Lock(); a.ctx = ctx; a.mu.Unlock() }
func (a *App) focus() {
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if ctx != nil {
		wruntime.WindowUnminimise(ctx)
		wruntime.WindowShow(ctx)
	}
}

// UpdateWindowSizeTitle uses the same logical window dimensions as Wails startup options.
func (a *App) UpdateWindowSizeTitle() {
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if ctx == nil {
		return
	}
	width, height := wruntime.WindowGetSize(ctx)
	if width > 0 && height > 0 {
		wruntime.WindowSetTitle(ctx, fmt.Sprintf("看个球 · 套票客户端 · %d × %d", width, height))
	}
}
func (a *App) GetState() agent.State                  { return a.service.Snapshot() }
func (a *App) GetRememberedForm() (agent.Form, error) { return a.service.Remembered() }
func (a *App) Login(form agent.Form) error {
	err := a.service.Login(form)
	if err != nil {
		a.logger.Warn("客户端登录失败")
	}
	return err
}
func (a *App) Logout() error                                { return a.service.Logout() }
func (a *App) GetTasks() (agent.SeasonView, error)          { return a.service.TaskView() }
func (a *App) CreateTask() (tasks.Task, error)              { return a.service.CreateTask() }
func (a *App) DeleteTask(id int64) error                    { return a.service.DeleteTask(id) }
func (a *App) GetProtocolProxy(kind string) (string, error) { return a.service.ProtocolProxy(kind) }
func (a *App) GetProtocolStatus() (protocols.Status, error) { return a.service.ProtocolStatus() }
func (a *App) ControlProtocol(action string, confirmed bool) error {
	return a.service.ControlProtocol(action, confirmed)
}
func (a *App) BeginAuthorization(id int64) (protocols.Attempt, error) {
	return a.service.BeginAuthorization(id)
}
func (a *App) GetAuthorization(id int64) (protocols.Attempt, error) {
	return a.service.Authorization(id)
}
func (a *App) ImportConfig() error {
	path, err := wruntime.OpenFileDialog(a.ctx, wruntime.OpenDialogOptions{Title: "选择客户端通信配置", Filters: []wruntime.FileFilter{{DisplayName: "看个球配置文件 (*.cfg)", Pattern: "*.cfg"}}})
	if err != nil {
		return fmt.Errorf("无法打开文件选择窗口")
	}
	if path == "" {
		return nil
	}
	return a.service.Import(path)
}
func (a *App) beforeClose(ctx context.Context) bool {
	a.mu.Lock()
	if a.allowClose {
		a.mu.Unlock()
		return false
	}
	if a.closing {
		a.mu.Unlock()
		return true
	}
	a.closing = true
	a.mu.Unlock()
	// Return to the Windows message loop before opening a native dialog.
	go func() {
		answer, err := wruntime.MessageDialog(ctx, wruntime.MessageDialogOptions{Type: wruntime.QuestionDialog, Title: "退出看个球", Message: "确定退出程序吗？客户端登录、扫码等待、账号维护和开售等待将结束；已启动的微信或 YYB 协议服务继续在后台运行。", Buttons: []string{"Yes", "No"}, DefaultButton: "Yes", CancelButton: "No"})
		a.mu.Lock()
		a.closing = false
		a.allowClose = err == nil && answer == "Yes"
		closeNow := a.allowClose
		a.mu.Unlock()
		if closeNow {
			wruntime.Quit(ctx)
		}
	}()
	return true
}
func fatal(message string) {
	text, _ := win.UTF16PtrFromString(message)
	title, _ := win.UTF16PtrFromString("看个球启动失败")
	win.MessageBox(0, text, title, 0x10)
	os.Exit(1)
}
func main() {
	exe, err := os.Executable()
	if err != nil {
		fatal("无法确定程序目录")
	}
	root := filepath.Dir(exe)
	// Explicit development override; packaged releases always use the executable folder by default.
	if value := os.Getenv("ROBOT_SEASON_AGENT_ROOT"); value != "" {
		root = value
	}
	root, err = filepath.Abs(root)
	if err != nil {
		fatal("无效的程序目录")
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		fatal("无法读取程序目录")
	}
	dataDir := filepath.Join(root, "data", "season-ticket")
	debugNetwork := os.Getenv("ROBOT_DEBUG") == "1"
	clientLogs := &tasks.RuntimeLogs{}
	logger := slog.New(slog.NewJSONHandler(clientLogs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	netdebug.Configure(nil, debugNetwork)
	db, err := store.Open(dataDir)
	if err != nil {
		fatal("本地数据库无法打开，请检查软件文件夹权限")
	}
	defer db.Close()
	enc, sign, err := trust.Load()
	if err != nil {
		fatal("软件内置配置密钥无效，请联系管理员重新打包")
	}
	service, err := agent.New(root, db, enc, sign, logger)
	if err != nil {
		fatal("客户端初始化失败")
	}
	defer service.Close()
	service.SetAlarmPlayer(orderalarm.NewNativePlayer(orderAlertAudio))
	if err := service.EnableProtocols(); err != nil {
		fatal("协议服务配置无法读取，请检查本地数据")
	}
	app := &App{service: service, clientLogs: clientLogs, logger: logger}
	lockID := fmt.Sprintf("robot-season-agent-%x", sha256.Sum256([]byte(strings.ToLower(root))))
	err = wails.Run(&options.App{Title: "看个球 · 套票客户端", Width: 1100, Height: 820, MinWidth: 1100, MinHeight: 820, BackgroundColour: options.NewRGB(23, 30, 41), AssetServer: &assetserver.Options{Assets: assets}, OnStartup: app.startup, OnBeforeClose: app.beforeClose, Bind: []interface{}{app}, SingleInstanceLock: &options.SingleInstanceLock{UniqueId: lockID, OnSecondInstanceLaunch: func(_ options.SecondInstanceData) { app.focus() }}, Windows: &windows.Options{WebviewUserDataPath: filepath.Join(dataDir, "webview"), Theme: windows.Dark}})
	if err != nil {
		logger.Error("desktop runtime failed")
		fatal("桌面窗口启动失败，请检查 WebView2 是否正确安装")
	}
}

func (a *App) CopyTaskLogs(id int64) error {
	view, err := a.service.TaskView()
	if err != nil {
		return err
	}
	for _, task := range view.Tasks {
		if task.ID == id {
			return a.copyLogs(task.Logs)
		}
	}
	return fmt.Errorf("任务不存在")
}

func (a *App) SaveTaskNote(id int64, note string) error { return a.service.SaveTaskNote(id, note) }
func (a *App) SaveTaskAddress(id int64, address *tasks.ShippingAddress) error {
	return a.service.SaveTaskAddress(id, address)
}

func (a *App) SaveSeasonSelection(id int64, tiers, names []string) error {
	return a.service.SaveSeasonSelection(id, tiers, names)
}
func (a *App) StartSeasonTasks(id int64) (agent.StartResult, error) {
	return a.service.StartSeasonTasks(id)
}
func (a *App) PrepareSeasonRepurchase(id int64) error {
	return a.service.PrepareSeasonRepurchase(id)
}
func (a *App) StopSeasonTasks(id int64) error        { return a.service.StopSeasonTasks(id) }
func (a *App) RefreshSeasonSale() error              { return a.service.RefreshSeasonSale() }
func (a *App) RefreshReferencePeople(id int64) error { return a.service.RefreshReferencePeople(id) }
func (a *App) GetTaskPersonDetails(id int64, personID string) (tasks.PersonView, error) {
	return a.service.TaskPersonDetails(id, personID)
}

func (a *App) SaveAutoRefreshSettings(settings agent.AutoRefreshSettings) error {
	return a.service.SaveAutoRefreshSettings(settings)
}
func (a *App) SaveSeasonOrderDelay(settings agent.SeasonOrderDelay) error {
	return a.service.SaveSeasonOrderDelay(settings)
}
func (a *App) GetFeishuStatus() (feishunotify.View, error)   { return a.service.GetFeishuStatus() }
func (a *App) TestFeishu() error                             { return a.service.TestFeishu() }
func (a *App) GetSeasonOrders() ([]agent.SeasonOrder, error) { return a.service.GetSeasonOrders() }

func (a *App) GetClientLogs() []tasks.Log                     { return a.clientLogs.Snapshot() }
func (a *App) GetTaskDebugLogs(id int64) ([]tasks.Log, error) { return a.service.TaskDebugLogs(id) }

func (a *App) CopyRuntimeLogs(id int64) error {
	var entries []tasks.Log
	if id == 0 {
		entries = a.GetClientLogs()
	} else {
		var err error
		entries, err = a.GetTaskDebugLogs(id)
		if err != nil {
			return err
		}
	}
	return a.copyLogs(entries)
}

func (a *App) copyLogs(entries []tasks.Log) error {
	var out strings.Builder
	for _, entry := range entries {
		at, err := time.Parse(time.RFC3339Nano, entry.At)
		stamp := entry.At
		if err == nil {
			stamp = at.Format("2006-01-02 15:04:05")
		}
		fmt.Fprintf(&out, "%s [%s] %s", stamp, entry.Level, entry.Text)
		if entry.Count > 1 {
			fmt.Fprintf(&out, "（%d 次）", entry.Count)
		}
		out.WriteByte('\n')
	}
	return wruntime.ClipboardSetText(a.ctx, out.String())
}
