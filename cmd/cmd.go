package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"text/template"

	"github.com/logrusorgru/aurora/v3"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/eureka-corp/aidx-cli/pkg"
	"github.com/eureka-corp/aidx-cli/pkg/config"
	"github.com/eureka-corp/aidx-cli/pkg/telemetry"
	"github.com/eureka-corp/aidx-cli/pkg/version"
)

var rootCmd = &cobra.Command{
	Use:   "aidx",
	Short: "Track your AI coding tool usage",
	Long: fmt.Sprintf("aidx v%s — Track your Claude Code and Codex usage", pkg.BuildVersion),
	Example: `  aidx push              Sync today's usage
  aidx push all          Sync all available data
  aidx push --days 7     Sync last 7 days
  aidx status            Show stats, chart, and leaderboard
  aidx --auto            Enable daily auto-push
  aidx --no-auto         Disable auto-push
  aidx auto logs         Show auto-push log`,
	CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
}

func colorFuncMap() template.FuncMap {
	au := aurora.NewAurora(true)
	return template.FuncMap{
		"cyan":    func(s any) string { return au.Cyan(s).String() },
		"green":   func(s any) string { return au.Green(s).String() },
		"yellow":  func(s any) string { return au.Yellow(s).String() },
		"heading": func(s string) string { return au.Bold(au.Blue(s)).String() },
	}
}

func init() {
	cobra.AddTemplateFuncs(colorFuncMap())
}

func Execute() error {
	if err := config.Setup(); err != nil {
		return fmt.Errorf("config setup: %w", err)
	}

	rootCmd.PersistentFlags().Bool("debug", false, "Enable debug logging")

	consoleWriter := zerolog.NewConsoleWriter(func(w *zerolog.ConsoleWriter) {
		w.PartsExclude = []string{zerolog.TimestampFieldName}
		w.Out = os.Stderr
	})
	log.Logger = log.With().Timestamp().Logger().Output(consoleWriter)
	zerolog.SetGlobalLevel(zerolog.Disabled)

	cobra.OnInitialize(func() {
		if rootCmd.Flag("debug").Value.String() == "true" {
			zerolog.SetGlobalLevel(zerolog.DebugLevel)
		}
	})

	rootCmd.PersistentPostRun = func(cmd *cobra.Command, args []string) {
		if pkg.BuildVersion != "main" {
			latest, hasUpdate := version.CheckForUpdate(pkg.BuildVersion)
			if hasUpdate {
				fmt.Fprintf(os.Stderr, "\n%s A new version is available: v%s → Run 'aidx update'\n",
					aurora.Red("!"), latest)
			}
		}
	}

	telemetry.Init(pkg.BuildVersion)
	defer telemetry.Close()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	cmdErr := rootCmd.ExecuteContext(ctx)

	if activeCmd, _, _ := rootCmd.Find(os.Args[1:]); activeCmd != nil {
		telemetry.TrackCommand(activeCmd.CommandPath(), cmdErr, pkg.BuildVersion)
	}

	return cmdErr
}
