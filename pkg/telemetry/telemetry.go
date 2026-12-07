package telemetry

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/posthog/posthog-go"
	"github.com/eureka-corp/aidx-cli/pkg/config"
)

const (
	posthogAPIKey = "REPLACE_WITH_POSTHOG_KEY"
	posthogHost   = "https://us.i.posthog.com"
	stateFileName = "telemetry.json"
	eventNameCLI  = "cli_command"
)

type state struct {
	Enabled     bool   `json:"enabled"`
	AnonymousID string `json:"anonymous_id"`
}

type Tracker struct {
	client    posthog.Client
	st        state
	startTime time.Time
}

var global *Tracker

func Init(buildVersion string) {
	if buildVersion == "main" {
		return
	}
	if os.Getenv("DO_NOT_TRACK") == "1" || os.Getenv("AIDX_TELEMETRY_DISABLED") == "1" {
		return
	}

	s := loadState()
	if !s.Enabled {
		return
	}

	client, err := posthog.NewWithConfig(posthogAPIKey, posthog.Config{
		Endpoint:  posthogHost,
		BatchSize: 1,
	})
	if err != nil {
		return
	}

	global = &Tracker{
		client:    client,
		st:        s,
		startTime: time.Now(),
	}
}

func TrackCommand(cmdPath string, err error, buildVersion string) {
	if global == nil {
		return
	}

	command := strings.TrimPrefix(cmdPath, "aidx ")
	status := "success"
	if err != nil {
		status = "error"
	}

	_ = global.client.Enqueue(posthog.Capture{
		DistinctId: global.st.AnonymousID,
		Event:      eventNameCLI,
		Properties: posthog.NewProperties().
			Set("command", command).
			Set("status", status).
			Set("duration_ms", time.Since(global.startTime).Milliseconds()).
			Set("cli_version", buildVersion).
			Set("os", runtime.GOOS).
			Set("arch", runtime.GOARCH),
	})
}

func Close() {
	if global == nil {
		return
	}
	global.client.Close()
}

func stateFilePath() string {
	return filepath.Join(config.GetDir(), stateFileName)
}

func loadState() state {
	s := state{Enabled: true, AnonymousID: generateAnonymousID()}
	data, err := os.ReadFile(stateFilePath())
	if err != nil {
		return s
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return state{Enabled: true, AnonymousID: generateAnonymousID()}
	}
	if s.AnonymousID == "" {
		s.AnonymousID = generateAnonymousID()
	}
	return s
}

func generateAnonymousID() string {
	hostname, _ := os.Hostname()
	username := ""
	if u, err := user.Current(); err == nil {
		username = u.Username
	}
	raw := fmt.Sprintf("aidx-cli:%s:%s", hostname, username)
	hash := sha256.Sum256([]byte(raw))
	return fmt.Sprintf("%x", hash[:16])
}
