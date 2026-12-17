package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: lrbench run|_server|diskprobe [flags]")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "run":
		runCommand(os.Args[2:])
	case "_server":
		serverCommand(os.Args[2:])
	case "diskprobe":
		diskProbeCommand(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		os.Exit(2)
	}
}

func serverCommand(args []string) {
	flags := flag.NewFlagSet("_server", flag.ExitOnError)
	specPath := flags.String("spec", "", "path to run spec")
	_ = flags.Parse(args)
	if *specPath == "" {
		fmt.Fprintln(os.Stderr, "-spec is required")
		os.Exit(2)
	}
	if err := runChildServer(*specPath); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}

func runCommand(args []string) {
	flags := flag.NewFlagSet("run", flag.ExitOnError)
	scenario := flags.String("scenario", "", "scenario name")
	out := flags.String("out", "result.json", "result JSON path")
	keep := flags.Bool("keep", false, "keep the temporary work directory")
	quiet := flags.Bool("quiet", false, "suppress the one-line summary")
	rate := flags.Float64("rate", 0, "override offered events per second")
	durationSeconds := flags.Float64("duration", 0, "override generation duration in seconds")
	spanDays := flags.Float64("span-days", 0, "override compressed virtual event-time span in days")
	wsClients := flags.Int("ws", -1, "override connected overlay websocket clients")
	prefill := flags.Int("prefill", 0, "override presence prefill count")
	persist := flags.Bool("persist", false, "override middleware persistence")
	churn := flags.Bool("churn", false, "override unique presence entry churn")
	chatOnly := flags.Bool("chat-only", false, "override the workload to ordinary chat messages only")
	goMaxProcs := flags.Int("gomaxprocs", 0, "override child and loader GOMAXPROCS")
	sampleMS := flags.Int("sample-ms", 0, "override timeline sample interval")
	_ = flags.Parse(args)
	if *scenario == "" {
		fmt.Fprintln(os.Stderr, "-scenario is required")
		os.Exit(2)
	}
	spec, err := makeSpec(*scenario, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
	o := scenarioOverrides{
		Out: *out, Keep: *keep, Rate: *rate,
		DurationMS: int64(*durationSeconds * 1000), VirtualDays: *spanDays,
		WSClients: *wsClients, Prefill: *prefill, Persist: *persist,
		ChatOnly: *chatOnly,
		Churn:    *churn, GoMaxProcs: *goMaxProcs, SampleMS: *sampleMS, Quiet: *quiet,
	}
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "prefill":
			o.PrefillSet = true
		case "persist":
			o.PersistSet = true
		case "churn":
			o.ChurnSet = true
		case "chat-only":
			o.ChatOnlySet = true
		}
	})
	applyOverrides(&spec, o)
	if spec.GoMaxProcs > 0 {
		runtime.GOMAXPROCS(spec.GoMaxProcs)
	}
	if _, err := runScenario(spec, *out, *keep, *quiet); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}
