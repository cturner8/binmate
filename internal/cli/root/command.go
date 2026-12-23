package root

import (
	"fmt"

	"github.com/spf13/cobra"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database/repository"
	"cturner8/binmate/internal/tui"
)

// Package variables will be set by cmd package
var (
	Config    *config.Config
	DBService *repository.Service
	runTUI    = func(dbService *repository.Service, cfg *config.Config) error {
		p := tui.InitProgram(dbService, cfg)
		_, err := p.Run()
		return err
	}
)

func NewCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "binmate",
		Short:         "An application for managing binary installations from remote repositories.",
		Long:          `An application for managing binary installations from remote repositories.`,
		SilenceUsage:  true,
		SilenceErrors: false,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if Config == nil {
				return fmt.Errorf("configuration not initialised")
			}
			if DBService == nil {
				return fmt.Errorf("database service not initialised")
			}
			if err := config.SyncToDatabase(*Config, DBService); err != nil {
				return fmt.Errorf("sync error: %w", err)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := runTUI(DBService, Config); err != nil {
				return fmt.Errorf("TUI error: %w", err)
			}
			return nil
		},
	}

	return cmd
}
