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
	"robot/apps/local-agent/internal/agent"
	"robot/apps/local-agent/internal/inventory"
	"robot/apps/local-agent/internal/netdebug"
	"robot/apps/local-agent/internal/orderalarm"
	"robot/apps/local-agent/internal/protocols"
	"robot/apps/local-agent/internal/store"
	"robot/apps/local-agent/internal/tasks"
	"robot/apps/local-agent/internal/trust"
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
		wruntime.WindowSetTitle(ctx, fmt.Sprintf("看个球 · 本地客户端 · %d × %d", width, height))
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
func (a *App) Logout() error                   { return a.service.Logout() }
func (a *App) GetTasks() (tasks.View, error)   { return a.service.TaskView() }
func (a *App) CreateTask() (tasks.Task, error) { return a.service.CreateTask() }
func (a *App) SaveDirectOrder(id int64, enabled bool) (int, error) {
	return a.service.SaveDirectOrder(id, enabled)
}
func (a *App) SaveTaskSeats(id int64, mode string, selected []string) error {
	return a.service.SaveTaskSeats(id, mode, selected)
}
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
		answer, err := wruntime.MessageDialog(ctx, wruntime.MessageDialogOptions{Type: wruntime.QuestionDialog, Title: "退出看个球", Message: "确定退出程序吗？客户端登录、扫码等待和账号维护将结束；已启动的微信或 YYB 协议服务继续在后台运行。", Buttons: []string{"Yes", "No"}, DefaultButton: "Yes", CancelButton: "No"})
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
	if value := os.Getenv("ROBOT_AGENT_ROOT"); value != "" {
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
	dataDir := filepath.Join(root, "data")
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
	service.SetDebugMode(os.Getenv("ROBOT_DEBUG") == "1")
	if err := service.EnableProtocols(); err != nil {
		fatal("协议服务配置无法读取，请检查本地数据")
	}
	app := &App{service: service, clientLogs: clientLogs, logger: logger}
	lockID := fmt.Sprintf("robot-agent-%x", sha256.Sum256([]byte(strings.ToLower(root))))
	err = wails.Run(&options.App{Title: "看个球 · 本地客户端", Width: 1100, Height: 820, MinWidth: 1100, MinHeight: 820, BackgroundColour: options.NewRGB(23, 30, 41), AssetServer: &assetserver.Options{Assets: assets}, OnStartup: app.startup, OnBeforeClose: app.beforeClose, Bind: []interface{}{app}, SingleInstanceLock: &options.SingleInstanceLock{UniqueId: lockID, OnSecondInstanceLaunch: func(_ options.SecondInstanceData) { app.focus() }}, Windows: &windows.Options{WebviewUserDataPath: filepath.Join(dataDir, "webview"), Theme: windows.Dark}})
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

func (a *App) RefreshTaskPeople(id int64, login bool) error {
	return a.service.RefreshTaskPeople(id, login)
}
func (a *App) SaveTaskPeople(id int64, ids []string) error { return a.service.SaveTaskPeople(id, ids) }
func (a *App) GetTaskPersonDetails(id int64, personID string) (tasks.PersonView, error) {
	return a.service.TaskPersonDetails(id, personID)
}

func (a *App) GetInventory() (agent.InventoryView, error)     { return a.service.InventoryView() }
func (a *App) SetSaleStopped(value bool) error                { return a.service.SetSaleStopped(value) }
func (a *App) GetOrderHistory() ([]agent.OrderDisplay, error) { return a.service.GetOrderHistory() }
func (a *App) RefreshOrderDetail(taskID int64, id string) error {
	return a.service.RefreshOrderDetail(taskID, id)
}
func (a *App) OrderAfterSale(taskID int64, id, action string) error {
	return a.service.OrderAfterSale(taskID, id, action)
}
func (a *App) DeleteOrderRecord(taskID int64, orderID string) error {
	return a.service.DeleteOrderRecord(taskID, orderID)
}
func (a *App) DeleteAllOrderRecords() error { return a.service.DeleteAllOrderRecords() }
func (a *App) RecoverInventory(id int64, action string) error {
	return a.service.RecoverInventory(id, action)
}
func (a *App) PrepareRepurchase(id int64, viewerIDs, seats []string, mode string) error {
	return a.service.PrepareRepurchase(id, viewerIDs, seats, mode)
}
func (a *App) SaveInventorySettings(v inventory.Settings) error {
	return a.service.SaveInventorySettings(v)
}
func (a *App) SaveAutoRefreshSettings(v agent.AutoRefreshSettings) error {
	return a.service.SaveAutoRefreshSettings(v)
}
func (a *App) SimulationSettings() agent.SimulationSettings { return a.service.SimulationSettings() }
func (a *App) SaveSimulationSettings(v agent.SimulationSettings) error {
	return a.service.SaveSimulationSettings(v)
}
func (a *App) StartSimulation(id int64) error           { return a.service.StartSimulation(id) }
func (a *App) SyncInventoryClock() error                { return a.service.SyncInventoryClock() }
func (a *App) StartInventory(id int64) error            { return a.service.StartInventory(id) }
func (a *App) StopInventory(id int64) error             { return a.service.StopInventory(id) }
func (a *App) SaveTaskCross(id int64, value bool) error { return a.service.SaveTaskCross(id, value) }
func (a *App) SaveTaskSeatRelaxation(id int64, enabled bool, afterSec int64) error {
	return a.service.SaveTaskSeatRelaxation(id, enabled, afterSec)
}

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
