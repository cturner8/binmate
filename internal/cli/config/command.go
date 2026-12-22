package configcmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database/repository"
)

// Package variables will be set by cmd package
var (
	Config    *config.Config
	DBService *repository.Service
)

func NewCommand() *cobra.Command {
	var (
		showJSON bool
	)

	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show or edit configuration",
		Long: `Display the current binmate configuration.

This shows the configuration file contents and database location.

Example:
  binmate config                 # Show config as table
  binmate config --json          # Show config as JSON`,
		SilenceUsage:  true,
		SilenceErrors: false,
		RunE: func(cmd *cobra.Command, args []string) error {
			if Config == nil {
				return fmt.Errorf("configuration not initialised")
			}
			output := cmd.OutOrStdout()
			if showJSON {
				jsonData, err := json.MarshalIndent(Config, "", "  ")
				if err != nil {
					return fmt.Errorf("failed to marshal config: %w", err)
				}
				fmt.Fprintln(output, string(jsonData))
				return nil
			}

			fmt.Fprintln(output, "binmate Configuration")
			fmt.Fprintln(output, "====================")
			fmt.Fprintf(output, "Binaries: %d\n", len(Config.Binaries))
			fmt.Fprintln(output)

			if len(Config.Binaries) > 0 {
				fmt.Fprintf(output, "%-20s %-15s %s\n", "ID", "Name", "Provider")
				fmt.Fprintln(output, "---")
				for _, b := range Config.Binaries {
					fmt.Fprintf(output, "%-20s %-15s %s:%s\n", b.Id, b.Name, b.Provider, b.Path)
				}
			}

			return nil
		},
	}

	cmd.Flags().BoolVar(&showJSON, "json", false, "Output configuration as JSON")

	return cmd
}
