package restic

import (
	"c0dermo/backup-samurai/lib"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sync"

	"github.com/rs/zerolog"
)

type ResticCommand struct {
	command          *exec.Cmd
	logger           *zerolog.Logger
	messageEvents    lib.EventManager[string]
	name             string
	ExitCode         int
	ExitErrorMessage string
}

func NewResticCommand(command *exec.Cmd, logger *zerolog.Logger, name string) *ResticCommand {
	resticCommand := ResticCommand{
		command:          command,
		messageEvents:    lib.NewEventManager[string](),
		logger:           logger,
		name:             name,
		ExitCode:         0,
		ExitErrorMessage: "",
	}
	return &resticCommand
}

type ResticJsonMessage struct {
	MessageType string `json:"message_type"`
}

func getResticMessageType(line string) string {
	var jsonMessage ResticJsonMessage
	err := json.Unmarshal([]byte(line), &jsonMessage)
	if err != nil {
		return ""
	}
	return jsonMessage.MessageType
}

func GetResticMessage[T any](line string, messageType string) (T, error) {
	var header ResticJsonMessage
	var message T
	err := json.Unmarshal([]byte(line), &header)
	if err != nil {
		return message, err
	}
	if header.MessageType != messageType {
		return message, fmt.Errorf("message is not of type %s", messageType)
	}
	err = json.Unmarshal([]byte(line), &message)
	return message, nil
}

type resticExitErrorMessage struct {
	ResticJsonMessage
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (c *ResticCommand) handleExitError(line string) {
	exitError, err := GetResticMessage[resticExitErrorMessage](line, "exit_error")
	if err != nil {
		c.logger.Err(err).Msg("An error occured while parsing restic exit_error")
	}
	c.ExitCode = exitError.Code
	c.ExitErrorMessage = exitError.Message
}

func (c *ResticCommand) handleOutput(line string) {
	c.messageEvents.Invoke("raw_output", line)
	messageType := getResticMessageType(line)
	if messageType == "" {
		return
	}
	c.messageEvents.Invoke(messageType, line)
}

func (c *ResticCommand) Run() error {
	c.messageEvents.On("exit_error", c.handleExitError)

	stdout, err := c.command.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := c.command.StderrPipe()
	if err != nil {
		return err
	}

	c.logger.Debug().Strs("cmd", c.command.Args).Msgf("Executing restic %s command", c.name)
	err = c.command.Start()
	if err != nil {
		return err
	}

	var wg sync.WaitGroup
	wg.Go(func() {
		lib.Stream(c.logger.With().Str("stream", "stdout").Logger(), stdout, c.handleOutput)
	})
	wg.Go(func() {
		lib.Stream(c.logger.With().Str("stream", "stderr").Logger(), stderr, c.handleOutput)
	})
	wg.Wait()

	err = c.command.Wait()
	if err != nil {
		exitError := &exec.ExitError{}
		if errors.As(err, &exitError) {
			c.ExitCode = exitError.ExitCode()
		} else {
			return err
		}
	}

	return nil
}

func (c *ResticCommand) Success() bool {
	return c.ExitCode == 0
}

func (c *ResticCommand) AsHandledError() *lib.HandledHandlerError {
	return &lib.HandledHandlerError{
		Message: fmt.Sprintf("Failed to run restic %s: exited with code %d (%s)", c.name, c.ExitCode, c.ExitErrorMessage),
	}
}
