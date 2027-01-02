package restic

import (
	"errors"
	"fmt"
	"os/exec"

	"github.com/rs/zerolog"
)

type ResticTestCommand struct {
	ResticCommand
}

func NewResticTestCommand(command *exec.Cmd, logger *zerolog.Logger) *ResticTestCommand {
	testCommand := ResticTestCommand{
		ResticCommand: *NewResticCommand(command, logger, "test"),
	}
	return &testCommand
}

func (c *ResticTestCommand) Success() bool {
	return c.RequiresInitialization() || c.ResticCommand.Success()
}

func (c *ResticTestCommand) RequiresInitialization() bool {
	return c.ExitCode == 10
}

func (c *ResticTestCommand) GetError() error {
	if c.ExitCode == 10 {
		return errors.New("restic repo does not exist and needs to be initialized")
	}
	if c.ExitCode == 11 {
		return errors.New("restic repository could not be locked")
	}
	if c.ExitCode == 12 {
		return errors.New("restic repository password incorrect")
	}
	if c.ExitCode != 0 {
		return fmt.Errorf("failed to establish restic repo connection: %d (%s)", c.ExitCode, c.ExitErrorMessage)
	}
	return nil
}
