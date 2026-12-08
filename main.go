// Command live-rechat is a portable live chat relay with a local web console.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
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
	"github.com/ohmykreee/live-rechat/internal/i18n"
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
		configPath   = ""
		dataDir      = ""
		dbPath       = ""
		host         = ""
		port         = 0
		https        = false
		tlsCert      = ""
		tlsKey       = ""
		logLevel     = ""
		debug        = false
		open         = false
		logTarget    = ""
		logMaxMB     = 0
		browserExe   = ""
		persistQueue = false
	)
	flags := flag.NewFlagSet("live-rechat", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Usage = func() {}
	flags.StringVar(&configPath, "config", "", "config file path")
	flags.StringVar(&dataDir, "data-dir", "", "data directory")
	flags.StringVar(&dbPath, "db", "", "database file path")
	flags.StringVar(&host, "host", "", "console listen address")
	flags.IntVar(&port, "port", 0, "console listen port")
	flags.BoolVar(&https, "https", false, "enable HTTPS")
	flags.StringVar(&tlsCert, "tls-cert", "", "HTTPS certificate file path (PEM)")
	flags.StringVar(&tlsKey, "tls-key", "", "HTTPS private key file path (PEM)")
	flags.StringVar(&logLevel, "loglevel", "", "log level: debug, info, warn, error")
	flags.BoolVar(&debug, "debug", false, "write debug logs (same as --loglevel debug)")
	flags.BoolVar(&open, "open", false, "open the console after startup")
	flags.StringVar(&logTarget, "log", "", "log output: stdout or a folder path")
	flags.IntVar(&logMaxMB, "log-max-mb", 0, "total log size limit (MB)")
	flags.StringVar(&browserExe, "browser", "", "browser executable path")
	flags.BoolVar(&persistQueue, "persist-queue", false, "persist the message queue next to the database")
	if err := flags.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage(flags, config.PreviewLanguage(config.Overrides{ConfigPath: configPath}))
			return
		}
		fmt.Fprintln(os.Stderr, err)
		printUsage(flags, i18n.DetectLanguage())
		os.Exit(2)
	}

	overrides := config.Overrides{
		ConfigPath:   configPath,
		DataDir:      dataDir,
		DatabasePath: dbPath,
		Host:         host,
		Port:         port,
		PortSet:      false,
		HTTPS:        nil,
		TLSCertFile:  tlsCert,
		TLSKeyFile:   tlsKey,
		LogLevel:     logLevel,
		Browser:      browserExe,
		Log:          logTarget,
		LogMaxMB:     logMaxMB,
	}
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "port":
			overrides.PortSet = true
		case "debug":
			value := debug
			overrides.Debug = &value
		case "https":
			value := https
			overrides.HTTPS = &value
		case "log-max-mb":
			overrides.LogMaxMBSet = true
		case "persist-queue":
			value := persistQueue
			overrides.PersistQueue = &value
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

	if open {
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
	lang := cfg.App.Language
	consoleLabel := i18n.Text(lang, "banner.console")
	configLabel := i18n.Text(lang, "banner.configFile")
	databaseLabel := i18n.Text(lang, "banner.database")
	logLabel := i18n.Text(lang, "banner.log")
	noteLabel := i18n.Text(lang, "banner.note")
	width := 0
	for _, label := range []string{consoleLabel, configLabel, databaseLabel, logLabel, noteLabel} {
		if current := displayWidth(label); current > width {
			width = current
		}
	}
	pad := func(label string) string {
		return label + strings.Repeat(" ", width-displayWidth(label)+1)
	}
	lines := []string{
		"",
		"  " + i18n.Text(lang, "banner.tagline"),
		bannerDivider,
	}
	for i, address := range addresses {
		if i == 0 {
			lines = append(lines, "  "+pad(consoleLabel)+address)
			continue
		}
		lines = append(lines, "  "+strings.Repeat(" ", width+1)+address)
	}
	logPathLabel := logPath
	if logPathLabel == "" {
		logPathLabel = i18n.Text(lang, "banner.logConsoleOnly")
	}
	lines = append(lines,
		"  "+pad(configLabel)+rt.ConfigPath,
		"  "+pad(databaseLabel)+rt.DatabasePath,
		"  "+pad(logLabel)+logPathLabel,
	)
	if config.HostIsLoopback(cfg.Server.Host) {
		lines = append(lines, bannerDivider)
	} else {
		lines = append(lines, bannerDivider, "  "+pad(noteLabel)+i18n.Text(lang, "banner.exposedWarning"))
	}
	lines = append(lines, "  "+i18n.Text(lang, "banner.exitHint"), "")
	return lines
}

// displayWidth counts terminal columns, treating CJK and full-width runes as
// two columns so banner labels line up in every language.
func displayWidth(text string) int {
	width := 0
	for _, r := range text {
		width += runeWidth(r)
	}
	return width
}

func runeWidth(r rune) int {
	switch {
	case r >= 0x1100 && r <= 0x115f,
		r >= 0x2e80 && r <= 0xa4cf,
		r >= 0xac00 && r <= 0xd7a3,
		r >= 0xf900 && r <= 0xfaff,
		r >= 0xfe30 && r <= 0xfe4f,
		r >= 0xff00 && r <= 0xff60,
		r >= 0xffe0 && r <= 0xffe6:
		return 2
	}
	return 1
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

func printUsage(flags *flag.FlagSet, lang string) {
	fmt.Fprintln(os.Stderr, i18n.Text(lang, "help.title"))
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, i18n.Text(lang, "help.usage"))
	fmt.Fprintln(os.Stderr, i18n.Text(lang, "help.versionCommand"))
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, i18n.Text(lang, "help.options"))
	flags.SetOutput(os.Stderr)
	flags.VisitAll(func(f *flag.Flag) {
		if key := flagMessageKeys[f.Name]; key != "" {
			f.Usage = i18n.Text(lang, key)
		}
	})
	flags.PrintDefaults()
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, i18n.Text(lang, "help.environment")+strings.Join(environmentNames, i18n.Text(lang, "list.separator")))
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, i18n.Text(lang, "help.examples"))
	fmt.Fprintln(os.Stderr, "  live-rechat --port 8420")
	fmt.Fprintln(os.Stderr, "  live-rechat --config config.toml --data-dir data --open")
	fmt.Fprintln(os.Stderr, "  live-rechat --https --tls-cert cert.pem --tls-key key.pem")
	fmt.Fprintln(os.Stderr, "  live-rechat --log logs --log-max-mb 50")
}

// flagMessageKeys maps flag names to camelCase dictionary keys, matching the
// frontend dictionary style instead of the kebab-case flag names.
var flagMessageKeys = map[string]string{
	"config":        "flag.config",
	"data-dir":      "flag.dataDir",
	"db":            "flag.db",
	"host":          "flag.host",
	"port":          "flag.port",
	"https":         "flag.https",
	"tls-cert":      "flag.tlsCert",
	"tls-key":       "flag.tlsKey",
	"loglevel":      "flag.logLevel",
	"debug":         "flag.debug",
	"open":          "flag.open",
	"log":           "flag.log",
	"log-max-mb":    "flag.logMaxMB",
	"browser":       "flag.browser",
	"persist-queue": "flag.persistQueue",
}

var environmentNames = []string{
	"LIVE_RECHAT_CONFIG",
	"LIVE_RECHAT_DATA_DIR",
	"LIVE_RECHAT_DB_PATH",
	"LIVE_RECHAT_HOST",
	"LIVE_RECHAT_PORT",
	"LIVE_RECHAT_HTTPS",
	"LIVE_RECHAT_TLS_CERT",
	"LIVE_RECHAT_TLS_KEY",
	"LIVE_RECHAT_LOGLEVEL",
	"LIVE_RECHAT_DEBUG",
	"LIVE_RECHAT_LOG",
	"LIVE_RECHAT_LOG_MAX_MB",
	"LIVE_RECHAT_BROWSER",
	"LIVE_RECHAT_PERSIST_QUEUE",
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
