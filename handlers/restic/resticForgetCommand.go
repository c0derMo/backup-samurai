package restic

import (
	"encoding/json"
	"os/exec"

	"github.com/rs/zerolog"
)

type ResticForgetCommand struct {
	ResticCommand
	Keep   int
	Remove int
}

func NewResticForgetCommand(command *exec.Cmd, logger *zerolog.Logger) *ResticForgetCommand {
	forgetCommand := ResticForgetCommand{
		ResticCommand: *NewResticCommand(command, logger, "forget"),
		Keep:          0,
		Remove:        0,
	}
	return &forgetCommand
}

type resticForgetSnapshotObject struct {
	ID string
}

type resticForgetOutputMessage struct {
	Keep   []resticForgetSnapshotObject
	Remove []resticForgetSnapshotObject
}

func (c *ResticForgetCommand) parseResticForgetOutput(line string) []resticForgetOutputMessage {
	var forgetMessage []resticForgetOutputMessage
	err := json.Unmarshal([]byte(line), &forgetMessage)
	if err != nil {
		c.logger.Err(err).Msg("failed to parse restic forget output")
	}
	return forgetMessage
}

func (c *ResticForgetCommand) handleRawOutput(line string) {
	forgetMessage := c.parseResticForgetOutput(line)
	for _, m := range forgetMessage {
		c.Keep += len(m.Keep)
		c.Remove += len(m.Remove)
	}

	c.logger.Info().Msgf("Restic forget was successful: %d snapshots are kept, %d snapshots are removed", c.Keep, c.Remove)
}

func (c *ResticForgetCommand) Run() error {
	c.messageEvents.On("raw_output", c.handleRawOutput)

	return c.ResticCommand.Run()
}
