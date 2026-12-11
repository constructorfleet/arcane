package recovery

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"getarcane.dev/arcane/v3/internal/config"
	"getarcane.dev/arcane/v3/internal/database"
)

var StageGitRestoreCmd = &cobra.Command{
	Use:   "stage-system-restore <archive.sqlite.gz.age>",
	Short: "Stage an encrypted System backup for the next HiveMind manager startup",
	Args:  cobra.ExactArgs(1),
	RunE:  stageGitRestore,
}

func stageGitRestore(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	var key string
	input, interactive := cmd.InOrStdin().(*os.File)
	if interactive && term.IsTerminal(int(input.Fd())) {
		cmd.PrintErr("Recovery key: ")
		value, readErr := term.ReadPassword(int(input.Fd()))
		cmd.PrintErrln()
		if readErr != nil {
			return fmt.Errorf("read recovery key: %w", readErr)
		}
		key = strings.TrimSpace(string(value))
	} else {
		scanner := bufio.NewScanner(cmd.InOrStdin())
		if !scanner.Scan() {
			return errors.New("provide the recovery key on stdin")
		}
		key = strings.TrimSpace(scanner.Text())
	}
	archive, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer func() { _ = archive.Close() }()
	if stageErr := database.StageSystemRestore(cmd.Context(), cfg.DatabaseURL, database.SystemRestoreSource{Archive: archive, RecoveryKey: key}); stageErr != nil {
		return stageErr
	}
	cmd.Println("System restore staged for the next HiveMind manager startup.")
	return nil
}
