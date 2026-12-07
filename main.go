// Command live-rechat is a portable live chat relay with a local web console.
package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/ohmykreee/live-rechat/internal/app"
	"github.com/ohmykreee/live-rechat/internal/browser"
	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/firewall"
	"github.com/ohmykreee/live-rechat/internal/logging"
	"github.com/ohmykreee/live-rechat/internal/server"
	"github.com/ohmykreee/live-rechat/internal/version"
)

//go:embed all:web/dist
var webAssets embed.FS

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--firewall-helper" {
		os.Exit(firewall.RunHelper(os.Args[2:]))
	}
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
		https      = flag.Bool("https", false, "启用 HTTPS")
		tlsCert    = flag.String("tls-cert", "", "HTTPS 证书文件路径（PEM）")
		tlsKey     = flag.String("tls-key", "", "HTTPS 私钥文件路径（PEM）")
		logLevel   = flag.String("loglevel", "", "日志级别：debug、info、warn、error")
		debug      = flag.Bool("debug", false, "输出调试日志（等同 --loglevel debug）")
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
		HTTPS:        nil,
		TLSCertFile:  *tlsCert,
		TLSKeyFile:   *tlsKey,
		LogLevel:     *logLevel,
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
		case "https":
			value := *https
			overrides.HTTPS = &value
		case "log-max-mb":
			overrides.LogMaxMBSet = true
		}
	})

	cfg, rt, err := config.Load(overrides)
	if err != nil {
		fmt.Fprintf(os.Stderr, "startup failed: %v\n", err)
		waitForKey()
		os.Exit(1)
	}

	logging.Configure(cfg.App.LogLevel)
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
		logger.Warn("log file unavailable, console only", "error", logErr)
	}
	if logPath != "" {
		logger.Info("log file opened", "path", logPath)
	}

	application, err := app.New(cfg, rt, logger)
	if err != nil {
		fmt.Fprintf(os.Stderr, "startup failed: %v\n", err)
		waitForKey()
		os.Exit(1)
	}
	webDist, err := fs.Sub(webAssets, "web/dist")
	if err != nil {
		fmt.Fprintf(os.Stderr, "startup failed: cannot read web assets: %v\n", err)
		waitForKey()
		os.Exit(1)
	}
	httpServer := server.New(application, logger, webDist)
	baseURL, err := httpServer.Listen()
	if err != nil {
		fmt.Fprintf(os.Stderr, "startup failed: %v\n", err)
		waitForKey()
		os.Exit(1)
	}
	urls := consoleURLs(cfg, baseURL)
	consoleURL := urls[0]

	printBanner(cfg, rt, urls, logPath)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	application.Start(ctx)
	// Check the newest GitHub release in the background so startup never waits
	// for the network; the console reads the result from /api/state.
	go application.RefreshUpdate(ctx)

	serveErr := make(chan error, 1)
	go func() { serveErr <- httpServer.Serve() }()

	if *open {
		controller := browser.New(logger)
		if err := controller.OpenURL(consoleURL, cfg.Browser.Executable, ""); err != nil {
			logger.Warn("browser launch failed, open the console URL manually", "error", err)
		}
	}

	select {
	case <-ctx.Done():
		fmt.Println("\nshutting down…")
	case err := <-serveErr:
		if err != nil {
			logger.Error("http server failed", "error", err)
		}
		cancel()
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer shutdownCancel()
	_ = httpServer.Shutdown(shutdownCtx)
	application.Stop()
	fmt.Println("stopped, config saved.")
}

func printVersion() {
	fmt.Printf("live-rechat %s\n", version.Display())
	fmt.Printf("commit: %s\n", version.Commit)
	fmt.Printf("built: %s\n", version.BuildTime)
	fmt.Printf("runtime: %s\n", version.GoVersion())
}

func printBanner(cfg config.Config, rt config.Runtime, addresses []string, logPath string) {
	for _, line := range bannerLines(cfg, rt, addresses, logPath) {
		fmt.Println(line)
	}
}

const bannerDivider = "  ─────────────────────────────────"

func bannerLines(cfg config.Config, rt config.Runtime, addresses []string, logPath string) []string {
	lines := []string{
		"",
		"  live-rechat · 直播消息汇流",
		bannerDivider,
	}
	for i, address := range addresses {
		if i == 0 {
			lines = append(lines, fmt.Sprintf("  控制台   %s", address))
			continue
		}
		lines = append(lines, fmt.Sprintf("           %s", address))
	}
	logLabel := logPath
	if logLabel == "" {
		logLabel = "仅控制台"
	}
	lines = append(lines,
		fmt.Sprintf("  配置文件 %s", rt.ConfigPath),
		fmt.Sprintf("  数据库   %s", rt.DatabasePath),
		fmt.Sprintf("  日志     %s", logLabel),
	)
	if config.HostIsLoopback(cfg.Server.Host) {
		lines = append(lines, bannerDivider)
	} else {
		lines = append(lines, bannerDivider, "  提示     当前监听地址可被其他设备访问，请确认网络环境安全。")
	}
	lines = append(lines, "  按 Ctrl+C 退出", "")
	return lines
}

// consoleURLs returns the console addresses in display order. The first entry
// is the primary address: the domain from the certificate when HTTPS uses one,
// otherwise the address the server listens on. Loopback and interface
// addresses follow so the console stays reachable when the certificate domain
// does not resolve on this machine. Duplicate addresses are dropped.
func consoleURLs(cfg config.Config, baseURL string) []string {
	urls := make([]string, 0, 3)
	seen := map[string]bool{}
	add := func(consoleURL string) {
		consoleURL = strings.TrimRight(strings.TrimSpace(consoleURL), "/") + "/"
		if consoleURL == "/" {
			return
		}
		key := strings.ToLower(consoleURL)
		if seen[key] {
			return
		}
		seen[key] = true
		urls = append(urls, consoleURL)
	}
	for _, domainURL := range certificateConsoleURLs(cfg) {
		add(domainURL)
	}
	add(baseURL)
	for _, externalURL := range externalConsoleURLs(cfg) {
		add(externalURL)
	}
	return urls
}

// certificateConsoleURLs lists HTTPS console URLs from the configured
// certificate. Without HTTPS enabled the certificate is inactive, so the
// banner must not suggest an HTTPS address that the server is not serving.
func certificateConsoleURLs(cfg config.Config) []string {
	if !cfg.Server.HTTPS {
		return nil
	}
	certPEM, _, err := cfg.TLSMaterial()
	if err != nil || len(certPEM) == 0 {
		return nil
	}
	domains := config.CertificateDomains(string(certPEM))
	urls := make([]string, 0, len(domains))
	for _, domain := range domains {
		urls = append(urls, fmt.Sprintf("https://%s:%d/", domain, cfg.Server.Port))
	}
	return urls
}

// externalConsoleURLs lists the machine's non-loopback addresses that are
// reachable through a wildcard listener. A listener bound to one specific
// address already has that address as its console URL.
func externalConsoleURLs(cfg config.Config) []string {
	host := strings.TrimSpace(cfg.Server.Host)
	if host == "" || strings.EqualFold(host, "localhost") {
		return nil
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil || !ip.IsUnspecified() {
		return nil
	}
	scheme := "http"
	if cfg.Server.HTTPS {
		scheme = "https"
	}
	addresses := externalInterfaceIPs()
	urls := make([]string, 0, len(addresses))
	for _, address := range addresses {
		hostPart := address.String()
		if address.To4() == nil {
			hostPart = "[" + hostPart + "]"
		}
		urls = append(urls, fmt.Sprintf("%s://%s:%d/", scheme, hostPart, cfg.Server.Port))
	}
	return urls
}

func externalInterfaceIPs() []net.IP {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var ipv4 []net.IP
	var ipv6 []net.IP
	for _, address := range addresses {
		network, ok := address.(*net.IPNet)
		if !ok {
			continue
		}
		ip := network.IP
		if ip == nil || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
			continue
		}
		if v4 := ip.To4(); v4 != nil {
			ip = v4
		}
		key := ip.String()
		if seen[key] {
			continue
		}
		seen[key] = true
		if ip.To4() != nil {
			ipv4 = append(ipv4, ip)
		} else {
			ipv6 = append(ipv6, ip)
		}
	}
	sort.Slice(ipv4, func(i, j int) bool { return ipv4[i].String() < ipv4[j].String() })
	sort.Slice(ipv6, func(i, j int) bool { return ipv6[i].String() < ipv6[j].String() })
	return append(ipv4, ipv6...)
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
	fmt.Fprintln(os.Stderr, "          LIVE_RECHAT_HOST、LIVE_RECHAT_PORT、LIVE_RECHAT_HTTPS、")
	fmt.Fprintln(os.Stderr, "          LIVE_RECHAT_TLS_CERT、LIVE_RECHAT_TLS_KEY、LIVE_RECHAT_LOGLEVEL、")
	fmt.Fprintln(os.Stderr, "          LIVE_RECHAT_DEBUG、LIVE_RECHAT_LOG、LIVE_RECHAT_LOG_MAX_MB、")
	fmt.Fprintln(os.Stderr, "          LIVE_RECHAT_BROWSER")
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, "示例：")
	fmt.Fprintln(os.Stderr, "  live-rechat --port 8420")
	fmt.Fprintln(os.Stderr, "  live-rechat --config config.toml --data-dir data --open")
	fmt.Fprintln(os.Stderr, "  live-rechat --https --tls-cert cert.pem --tls-key key.pem")
	fmt.Fprintln(os.Stderr, "  live-rechat --log logs --log-max-mb 50")
}

func waitForKey() {
	// Only pause when a console is attached; redirected input exits immediately.
	stat, err := os.Stdin.Stat()
	if err != nil || (stat.Mode()&os.ModeCharDevice) == 0 {
		return
	}
	fmt.Fprintln(os.Stderr, "press enter to exit…")
	var line string
	_, _ = fmt.Fscanln(os.Stdin, &line)
}
