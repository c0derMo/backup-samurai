package restic

import (
	"os/exec"
	"strconv"

	"github.com/rs/zerolog"
)

type ResticCheckCommand struct {
	ResticCommand
	summaryMessage resticCheckSummaryMessage
}

func NewResticCheckCommand(command *exec.Cmd, logger *zerolog.Logger) *ResticCheckCommand {
	checkCommand := ResticCheckCommand{
		ResticCommand:  *NewResticCommand(command, logger, "check"),
		summaryMessage: resticCheckSummaryMessage{},
	}
	return &checkCommand
}

type resticCheckSummaryMessage struct {
	ResticJsonMessage
	NumErrors          int64    `json:"num_errors"`
	BrokenPacks        []string `json:"broken_packs"`
	SuggestRepairIndex bool     `json:"suggest_repair_index"`
	SuggestPrune       bool     `json:"suggest_prune"`
}

type resticCheckErrorMessage struct {
	ResticJsonMessage
	Message string `json:"message"`
}

func (c *ResticCheckCommand) handleSummary(line string) {
	summaryMessage, err := GetResticMessage[resticCheckSummaryMessage](line, "summary")
	if err != nil {
		c.logger.Err(err).Msg("An error occured while parsing restic check summary")
		return
	}
	c.summaryMessage = summaryMessage
	actionRecommended := summaryMessage.NumErrors > 0 || len(summaryMessage.BrokenPacks) > 0 || summaryMessage.SuggestRepairIndex || summaryMessage.SuggestPrune
	suffix := ""
	if summaryMessage.SuggestRepairIndex {
		suffix += " Repair index suggested."
	}
	if summaryMessage.SuggestPrune {
		suffix += " Prune suggested."
	}
	var event *zerolog.Event
	if actionRecommended {
		event = c.logger.Warn()
	} else {
		event = c.logger.Info()
	}
	event.Msgf("Restic check was completed. Errors %d. Broken packs: %d.%s", summaryMessage.NumErrors, len(summaryMessage.BrokenPacks), suffix)
}

func (c *ResticCheckCommand) handleError(line string) {
	errorMessage, err := GetResticMessage[resticCheckErrorMessage](line, "error")
	if err != nil {
		c.logger.Err(err).Msg("An error occured while parsing restic check error")
		return
	}
	c.logger.Error().Str("errorMessage", errorMessage.Message).Msg("Restic reported an error:")
}

func (c *ResticCheckCommand) Run() error {
	c.messageEvents.On("summary", c.handleSummary)
	c.messageEvents.On("error", c.handleError)

	return c.ResticCommand.Run()
}

func (c *ResticCheckCommand) AddSuccessData(data *map[string]string) {
	if !c.Success() {
		return
	}

	(*data)["check.num_errors"] = strconv.FormatInt(c.summaryMessage.NumErrors, 10)
	(*data)["check.num_broken_packs"] = strconv.Itoa(len(c.summaryMessage.BrokenPacks))
	if c.summaryMessage.SuggestRepairIndex {
		(*data)["check.suggest_repair_index"] = "yes"
	} else {
		(*data)["check.suggest_repair_index"] = "no"
	}
	if c.summaryMessage.SuggestPrune {
		(*data)["check.suggest_prune"] = "yes"
	} else {
		(*data)["check.suggest_prune"] = "no"
	}
}
