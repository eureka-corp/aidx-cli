package cmd

import (
	"github.com/spf13/cobra"
	"github.com/eureka-corp/aidx-cli/pkg"
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the CLI version",
	Run: func(_ *cobra.Command, _ []string) {
		pkg.PrintVersion()
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
