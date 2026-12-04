// Command live-rechat is a portable live chat relay with a local web console.
package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"ohmykreee/live-rechat/internal/app"
	"ohmykreee/live-rechat/internal/browser"
	"ohmykreee/live-rechat/internal/config"
	"ohmykreee/live-rechat/internal/logging"
	"ohmykreee/live-rechat/internal/server"
	"ohmykreee/live-rechat/internal/version"
)

//go:embed all:web/dist
var webAssets embed.FS

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "version" || os.Args[1] == "--version" || os.Args[1] == "-v") {
		printVersion()
		return
	}
	var (
		configPath = flag.String("config", "", "配置文件路径")
		dataDir    = flag.String("data-dir", "", "数据目录")
		dbPath     = flag.String("db", "", "数据库文件路径")
		host       = flag.String("host", "", "网页监听地址")
		port       = flag.Int("port", 0, "网页监听端口")
		debug      = flag.Bool("debug", false, "输出调试日志")
		open       = flag.Bool("open", false, "启动后打开控制台")
		logTarget  = flag.String("log", "", "日志输出：stdout 或文件夹路径")
		logMaxMB   = flag.Int("log-max-mb", 0, "日志总大小上限（MB）")
		browserExe = flag.String("browser", "", "浏览器可执行文件路径")
	)
	flag.Usage = usage
	flag.Parse()

	overrides := config.Overrides{
		ConfigPath:   *configPath,
		DataDir:      *dataDir,
		DatabasePath: *dbPath,
		Host:         *host,
		Port:         *port,
		PortSet:      false,
		Browser:      *browserExe,
		Log:          *logTarget,
		LogMaxMB:     *logMaxMB,
	}
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "port":
			overrides.PortSet = true
		case "debug":
			value := *debug
			overrides.Debug = &value
		case "log-max-mb":
			overrides.LogMaxMBSet = true
		}
	})

	cfg, rt, err := config.Load(overrides)
	if err != nil {
		fmt.Fprintf(os.Stderr, "启动失败：%v\n", err)
		waitForKey()
		os.Exit(1)
	}

	logging.Configure(cfg.App.Debug)
	logger, logCloser, logPath, logErr := logging.New(logging.Options{
		Output:   cfg.App.LogOutput,
		Dir:      cfg.App.LogDir,
		ExeDir:   rt.ExeDir,
		MaxBytes: int64(cfg.App.LogMaxMB) * 1024 * 1024,
	})
	if logCloser != nil {
		defer logCloser.Close()
	}
	if logErr != nil {
		logger.Warn("无法初始化日志文件，已改为仅输出到控制台", "error", logErr)
	}
	if logPath != "" {
		logger.Info("日志文件已创建", "path", logPath)
	}

	application, err := app.New(cfg, rt, logger)
	if err != nil {
		fmt.Fprintf(os.Stderr, "启动失败：%v\n", err)
		waitForKey()
		os.Exit(1)
	}
	webDist, err := fs.Sub(webAssets, "web/dist")
	if err != nil {
		fmt.Fprintf(os.Stderr, "启动失败：无法读取网页界面：%v\n", err)
		waitForKey()
		os.Exit(1)
	}
	httpServer := server.New(application, logger, webDist)
	baseURL, err := httpServer.Listen()
	if err != nil {
		fmt.Fprintf(os.Stderr, "启动失败：%v\n", err)
		waitForKey()
		os.Exit(1)
	}
	consoleURL := strings.TrimRight(baseURL, "/") + "/"
	overlayURL := strings.TrimRight(baseURL, "/") + "/overlay"

	printBanner(cfg, rt, consoleURL, overlayURL)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	application.Start(ctx)

	serveErr := make(chan error, 1)
	go func() { serveErr <- httpServer.Serve() }()

	if *open {
		controller := browser.New(logger)
		if err := controller.OpenURL(consoleURL, cfg.Browser.Executable, ""); err != nil {
			logger.Warn("无法自动打开浏览器，请手动访问控制台地址", "error", err)
		}
	}

	select {
	case <-ctx.Done():
		fmt.Println("\n正在关闭…")
	case err := <-serveErr:
		if err != nil {
			logger.Error("网页服务异常停止", "error", err)
		}
		cancel()
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer shutdownCancel()
	_ = httpServer.Shutdown(shutdownCtx)
	application.Stop()
	fmt.Println("已退出。配置已保存。")
}

func printVersion() {
	fmt.Printf("live-rechat %s\n", version.Version)
	fmt.Printf("提交：%s\n", version.Commit)
	fmt.Printf("构建时间：%s\n", version.BuildTime)
	fmt.Printf("运行环境：%s\n", version.GoVersion())
}

func printBanner(cfg config.Config, rt config.Runtime, consoleURL, overlayURL string) {
	fmt.Println()
	fmt.Println("  live-rechat · 直播消息汇流")
	fmt.Println("  ─────────────────────────────────")
	fmt.Printf("  控制台   %s\n", consoleURL)
	fmt.Printf("  弹幕层   %s\n", overlayURL)
	fmt.Printf("  配置文件 %s\n", rt.ConfigPath)
	fmt.Printf("  数据库   %s\n", rt.DatabasePath)
	if !config.HostIsLoopback(cfg.Server.Host) {
		fmt.Println("  提示     当前监听地址可被其他设备访问，请确认网络环境安全。")
	}
	fmt.Println("  按 Ctrl+C 退出")
	fmt.Println()
}

func usage() {
	fmt.Fprintln(os.Stderr, "live-rechat — 聚合直播弹幕、礼物与在场状态")
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, "用法：live-rechat [选项]")
	fmt.Fprintln(os.Stderr, "      live-rechat version")
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, "选项：")
	flag.PrintDefaults()
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, "环境变量：LIVE_RECHAT_CONFIG、LIVE_RECHAT_DATA_DIR、LIVE_RECHAT_DB_PATH、")
	fmt.Fprintln(os.Stderr, "          LIVE_RECHAT_HOST、LIVE_RECHAT_PORT、LIVE_RECHAT_DEBUG、")
	fmt.Fprintln(os.Stderr, "          LIVE_RECHAT_LOG、LIVE_RECHAT_LOG_MAX_MB、LIVE_RECHAT_BROWSER")
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, "示例：")
	fmt.Fprintln(os.Stderr, "  live-rechat --port 8420")
	fmt.Fprintln(os.Stderr, "  live-rechat --config config.toml --data-dir data --open")
	fmt.Fprintln(os.Stderr, "  live-rechat --log logs --log-max-mb 50")
}

func waitForKey() {
	// Only pause when a console is attached; redirected input exits immediately.
	stat, err := os.Stdin.Stat()
	if err != nil || (stat.Mode()&os.ModeCharDevice) == 0 {
		return
	}
	fmt.Fprintln(os.Stderr, "按回车键退出…")
	var line string
	_, _ = fmt.Fscanln(os.Stdin, &line)
}
