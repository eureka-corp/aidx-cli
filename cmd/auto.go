package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/logrusorgru/aurora/v3"
	"github.com/spf13/cobra"
	"github.com/eureka-corp/aidx-cli/pkg/config"
	"github.com/eureka-corp/aidx-cli/pkg/output"
)

const plistLabel = "com.aidx.auto-push"

var autoCmd = &cobra.Command{
	Use:   "auto [logs]",
	Short: "Enable/disable daily auto-push or show logs",
	Long: `Manage automatic daily usage sync.

  aidx auto             Show auto-push status
  aidx --auto           Enable daily auto-push (OS scheduler)
  aidx --no-auto        Disable auto-push
  aidx auto logs        Show auto-push log`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 1 && args[0] == "logs" {
			return showAutoLogs()
		}
		return showAutoStatus()
	},
}

func init() {
	rootCmd.AddCommand(autoCmd)
	rootCmd.Flags().Bool("auto", false, "Enable daily auto-push (OS scheduler)")
	rootCmd.Flags().Bool("no-auto", false, "Disable auto-push")
	rootCmd.Flags().String("time", "21:00", "Set auto-push time (HH:MM)")

	origRun := rootCmd.RunE
	rootCmd.RunE = func(cmd *cobra.Command, args []string) error {
		enableAuto, _ := cmd.Flags().GetBool("auto")
		disableAuto, _ := cmd.Flags().GetBool("no-auto")

		if enableAuto {
			pushTime, _ := cmd.Flags().GetString("time")
			return enableAutoPush(pushTime)
		}
		if disableAuto {
			return disableAutoPush()
		}
		if origRun != nil {
			return origRun(cmd, args)
		}
		return cmd.Help()
	}
}

func showAutoStatus() error {
	au := aurora.NewAurora(true)

	if runtime.GOOS == "darwin" {
		plistPath := plistFilePath()
		if _, err := os.Stat(plistPath); err == nil {
			fmt.Printf("  %s Auto-push is %s\n", output.IconSuccess, au.Green("enabled"))
			fmt.Printf("  %s Plist: %s\n", output.IconInfo, au.Faint(plistPath))
			return nil
		}
	}

	fmt.Printf("  %s Auto-push is %s\n", output.IconInfo, au.Faint("disabled"))
	fmt.Printf("  Run %s to enable\n", au.Cyan("aidx --auto"))
	return nil
}

func showAutoLogs() error {
	logPath := filepath.Join(config.GetDir(), "auto-push.log")
	data, err := os.ReadFile(logPath)
	if err != nil {
		return fmt.Errorf("no auto-push logs found at %s", logPath)
	}

	lines := strings.Split(string(data), "\n")
	// Show last 20 lines
	start := len(lines) - 20
	if start < 0 {
		start = 0
	}
	for _, line := range lines[start:] {
		if line != "" {
			fmt.Println(line)
		}
	}
	return nil
}

func enableAutoPush(pushTime string) error {
	au := aurora.NewAurora(true)

	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return fmt.Errorf("auto-push only supported on macOS and Linux")
	}

	// Find aidx binary
	aidxPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("cannot find aidx binary: %w", err)
	}

	parts := strings.Split(pushTime, ":")
	if len(parts) != 2 {
		return fmt.Errorf("invalid time format, use HH:MM")
	}
	hour, minute := parts[0], parts[1]

	logPath := filepath.Join(config.GetDir(), "auto-push.log")

	if runtime.GOOS == "darwin" {
		return installLaunchd(aidxPath, hour, minute, logPath, au)
	}
	return installCron(aidxPath, hour, minute, logPath, au)
}

func disableAutoPush() error {
	au := aurora.NewAurora(true)

	if runtime.GOOS == "darwin" {
		plistPath := plistFilePath()
		_ = exec.Command("launchctl", "unload", plistPath).Run()
		_ = os.Remove(plistPath)
		fmt.Printf("  %s Auto-push %s\n", output.IconSuccess, au.Yellow("disabled"))
		return nil
	}

	// Linux: remove cron entry
	out, _ := exec.Command("crontab", "-l").Output()
	lines := strings.Split(string(out), "\n")
	var filtered []string
	for _, line := range lines {
		if !strings.Contains(line, "aidx push") {
			filtered = append(filtered, line)
		}
	}
	newCron := strings.Join(filtered, "\n")
	cmd := exec.Command("crontab", "-")
	cmd.Stdin = strings.NewReader(newCron)
	_ = cmd.Run()

	fmt.Printf("  %s Auto-push %s\n", output.IconSuccess, au.Yellow("disabled"))
	return nil
}

func plistFilePath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", plistLabel+".plist")
}

func installLaunchd(aidxPath, hour, minute, logPath string, au aurora.Aurora) error {
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>push</string>
  </array>
  <key>StartCalendarInterval</key>
  <dict>
    <key>Hour</key>
    <integer>%s</integer>
    <key>Minute</key>
    <integer>%s</integer>
  </dict>
  <key>StandardOutPath</key>
  <string>%s</string>
  <key>StandardErrorPath</key>
  <string>%s</string>
</dict>
</plist>`, plistLabel, aidxPath, hour, minute, logPath, logPath)

	plistPath := plistFilePath()
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		return fmt.Errorf("create LaunchAgents dir: %w", err)
	}

	if err := os.WriteFile(plistPath, []byte(plist), 0o644); err != nil {
		return fmt.Errorf("write plist: %w", err)
	}

	if err := exec.Command("launchctl", "load", plistPath).Run(); err != nil {
		return fmt.Errorf("launchctl load: %w", err)
	}

	fmt.Printf("  %s Auto-push %s at %s:%s daily\n", output.IconSuccess, au.Green("enabled"), hour, minute)
	fmt.Printf("  %s Logs: %s\n", output.IconInfo, au.Faint(logPath))
	return nil
}

func installCron(aidxPath, hour, minute, logPath string, au aurora.Aurora) error {
	cronLine := fmt.Sprintf("%s %s * * * %s push >> %s 2>&1", minute, hour, aidxPath, logPath)

	out, _ := exec.Command("crontab", "-l").Output()
	existing := string(out)

	// Remove old aidx entries
	lines := strings.Split(existing, "\n")
	var filtered []string
	for _, line := range lines {
		if !strings.Contains(line, "aidx push") {
			filtered = append(filtered, line)
		}
	}
	filtered = append(filtered, cronLine)
	newCron := strings.Join(filtered, "\n") + "\n"

	cmd := exec.Command("crontab", "-")
	cmd.Stdin = strings.NewReader(newCron)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("install crontab: %w", err)
	}

	fmt.Printf("  %s Auto-push %s at %s:%s daily\n", output.IconSuccess, au.Green("enabled"), hour, minute)
	fmt.Printf("  %s Logs: %s\n", output.IconInfo, au.Faint(logPath))
	return nil
}
