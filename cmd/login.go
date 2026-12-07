package cmd

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"time"

	"github.com/logrusorgru/aurora/v3"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/eureka-corp/aidx-cli/pkg/config"
	"github.com/eureka-corp/aidx-cli/pkg/output"
)

type initResponse struct {
	Code      string `json:"code"`
	VerifyURL string `json:"verify_url"`
	ExpiresAt string `json:"expires_at"`
}

type pollResponse struct {
	Status   string `json:"status"`
	Token    string `json:"token,omitempty"`
	Username string `json:"username,omitempty"`
	UserID   string `json:"user_id,omitempty"`
}

var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Log in to aidx via browser",
	RunE: func(cmd *cobra.Command, _ []string) error {
		return runLogin(cmd)
	},
}

func init() {
	rootCmd.AddCommand(loginCmd)
}

func runLogin(_ *cobra.Command) error {
	apiURL := getAPIURL()
	au := aurora.NewAurora(true)

	fmt.Println(au.Bold("Logging in to aidx..."))
	fmt.Println()

	// Init auth code
	resp, err := http.Post(apiURL+"/api/auth/cli/init", "application/json", nil)
	if err != nil {
		return fmt.Errorf("could not reach API: %w", err)
	}
	defer resp.Body.Close()

	var initResp initResponse
	if err := json.NewDecoder(resp.Body).Decode(&initResp); err != nil {
		return fmt.Errorf("invalid API response: %w", err)
	}

	fmt.Printf("Your code: %s\n", au.Bold(au.Cyan(initResp.Code)))
	fmt.Println()
	fmt.Println("Opening browser to verify...")
	fmt.Println(au.Faint(initResp.VerifyURL))

	openBrowser(initResp.VerifyURL)

	fmt.Println()
	fmt.Print(au.Faint("Waiting for verification..."))

	// Poll for completion
	for i := 0; i < 120; i++ {
		time.Sleep(2 * time.Second)

		body, _ := json.Marshal(map[string]string{"code": initResp.Code})
		pollResp, err := http.Post(apiURL+"/api/auth/cli/poll", "application/json", bytes.NewReader(body))
		if err != nil {
			continue
		}

		var poll pollResponse
		json.NewDecoder(pollResp.Body).Decode(&poll)
		pollResp.Body.Close()

		if poll.Status == "completed" && poll.Token != "" {
			fmt.Println()
			fmt.Printf("\n%s Logged in as %s\n", output.IconSuccess, au.Bold(poll.Username))

			viper.Set("token", poll.Token)
			viper.Set("username", poll.Username)
			viper.Set("user_id", poll.UserID)
			viper.Set("api_url", apiURL)
			viper.Set("device_id", getDeviceID())
			viper.Set("device_name", getDeviceName())

			return config.Save()
		}

		if poll.Status == "expired" {
			fmt.Println()
			return fmt.Errorf("code expired — run 'aidx login' again")
		}
	}

	fmt.Println()
	return fmt.Errorf("login timed out — run 'aidx login' again")
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	default:
		return
	}
	_ = cmd.Start()
}

func getAPIURL() string {
	if url := os.Getenv("AIDX_API_URL"); url != "" {
		return url
	}
	if url := viper.GetString("api_url"); url != "" {
		return url
	}
	return "https://aidx.erk.im"
}

func getDeviceID() string {
	hostname, _ := os.Hostname()
	username := ""
	if u, err := user.Current(); err == nil {
		username = u.Username
	}
	raw := fmt.Sprintf("%s:%s", hostname, username)
	hash := sha256.Sum256([]byte(raw))
	return fmt.Sprintf("%x", hash[:16])
}

func getDeviceName() string {
	hostname, _ := os.Hostname()
	return hostname
}
