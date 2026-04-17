package cmd

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{
	Use:           "lakehouse-platform",
	Short:         "Lakehouse platform backend control plane",
	SilenceUsage:  true,
	SilenceErrors: true,
}

func Execute() error {
	return rootCmd.Execute()
}
