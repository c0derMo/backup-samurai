package restic

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/rs/zerolog"
)

type ResticBackupCommand struct {
	ResticCommand
	reportProgress bool
	summaryMessage resticBackupSummaryMessage
}

func NewResticBackupCommand(command *exec.Cmd, logger *zerolog.Logger, reportProgress bool) *ResticBackupCommand {
	backupCommand := ResticBackupCommand{
		ResticCommand:  *NewResticCommand(command, logger, "backup"),
		reportProgress: reportProgress,
		summaryMessage: resticBackupSummaryMessage{},
	}
	return &backupCommand
}

type resticBackupErrorMessage struct {
	ResticJsonMessage
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
	During string `json:"during"`
	Item   string `json:"item"`
}

type resticBackupStatusMessage struct {
	ResticJsonMessage
	SecondsElapsed   uint64   `json:"seconds_elapsed"`
	SecondsRemaining uint64   `json:"seconds_remaining"`
	PercentDone      float64  `json:"percent_done"`
	TotalFiles       uint64   `json:"total_files"`
	FilesDone        uint64   `json:"files_done"`
	TotalBytes       uint64   `json:"total_bytes"`
	BytesDone        uint64   `json:"bytes_done"`
	ErrorCount       uint64   `json:"error_count"`
	CurrentFiles     []string `json:"current_files"`
}

type resticBackupSummaryMessage struct {
	ResticJsonMessage
	FilesNew            int     `json:"files_new"`
	FilesChanged        int     `json:"files_changed"`
	FilesUnmodified     int     `json:"files_unmodified"`
	DirsNew             int     `json:"dirs_new"`
	DirsChanged         int     `json:"dirs_changed"`
	DirsUnmodified      int     `json:"dirs_unmodified"`
	DataAdded           uint64  `json:"data_added"`
	DataCompressedAdded uint64  `json:"data_added_packed"`
	TotalFilesProcessed uint64  `json:"total_files_processed"`
	TotalBytesProcessed uint64  `json:"total_bytes_processed"`
	TimeTaken           float64 `json:"total_duration"`
}

func (c *ResticBackupCommand) handleError(line string) {
	errorMessage, err := GetResticMessage[resticBackupErrorMessage](line, "error")
	if err != nil {
		c.logger.Err(err).Msg("An error occured while parsing restic backup error")
		return
	}
	c.logger.Error().Str("errorMessage", errorMessage.Error.Message).Str("item", errorMessage.Item).Str("during", errorMessage.During).Msg("Restic reported an error:")
}

func (c *ResticBackupCommand) handleStatus(line string) {
	if !c.reportProgress {
		return
	}
	statusMessage, err := GetResticMessage[resticBackupStatusMessage](line, "status")
	if err != nil {
		c.logger.Err(err).Msg("An error occured while parsing restic backup status")
		return
	}
	var elapsedStr, remainingStr string
	elapsed, err := time.ParseDuration(fmt.Sprintf("%ds", statusMessage.SecondsElapsed))
	if err != nil {
		elapsedStr = "??"
	} else {
		elapsedStr = elapsed.String()
	}
	remaining, err := time.ParseDuration(fmt.Sprintf("%ds", statusMessage.SecondsRemaining))
	if err != nil {
		remainingStr = "??"
	} else {
		remainingStr = remaining.String()
	}
	c.logger.Info().Msgf("Restic backup progress: %.02f%%, %s elapsed, %s remaining", statusMessage.PercentDone*100, elapsedStr, remainingStr)
}

func (c *ResticBackupCommand) handleSummary(line string) {
	summaryMessage, err := GetResticMessage[resticBackupSummaryMessage](line, "summary")
	if err != nil {
		c.logger.Err(err).Msg("An error occured while parsing restic backup summary")
		return
	}
	c.summaryMessage = summaryMessage
	c.logger.Info().Msgf("Restic backup successful in %.02fs, processing %d files (%s bytes), adding %s bytes (%s compressed) to the backup.",
		summaryMessage.TimeTaken,
		summaryMessage.TotalFilesProcessed,
		humanize.Bytes(summaryMessage.TotalBytesProcessed),
		humanize.Bytes(summaryMessage.DataAdded),
		humanize.Bytes(summaryMessage.DataCompressedAdded),
	)
	c.logger.Info().Msgf("Files: %d new, %d changed, %d unmodified",
		summaryMessage.FilesNew,
		summaryMessage.FilesChanged,
		summaryMessage.FilesUnmodified,
	)
	c.logger.Info().Msgf("Directories: %d new, %d changed, %d unmodified",
		summaryMessage.DirsNew,
		summaryMessage.DirsChanged,
		summaryMessage.DirsUnmodified,
	)
}

func (c *ResticBackupCommand) Run() error {
	c.messageEvents.On("error", c.handleError)
	c.messageEvents.On("summary", c.handleSummary)
	if c.reportProgress {
		c.command.Env = append(os.Environ(), "RESTIC_PROGRESS_FPS=0.1666")
		c.messageEvents.On("status", c.handleStatus)
	}

	return c.ResticCommand.Run()
}

func (c *ResticBackupCommand) AddSuccessData(data *map[string]string) {
	if !c.Success() {
		return
	}

	(*data)["backup.files_new"] = strconv.Itoa(c.summaryMessage.FilesNew)
	(*data)["backup.files_changed"] = strconv.Itoa(c.summaryMessage.FilesChanged)
	(*data)["backup.files_unmodified"] = strconv.Itoa(c.summaryMessage.FilesUnmodified)
	(*data)["backup.dirs_new"] = strconv.Itoa(c.summaryMessage.DirsNew)
	(*data)["backup.dirs_changed"] = strconv.Itoa(c.summaryMessage.DirsChanged)
	(*data)["backup.dirs_unmodified"] = strconv.Itoa(c.summaryMessage.DirsUnmodified)
	(*data)["backup.data_added"] = strconv.FormatUint(c.summaryMessage.DataAdded, 10)
	(*data)["backup.data_compressed_added"] = strconv.FormatUint(c.summaryMessage.DataCompressedAdded, 10)
	(*data)["backup.total_files_processed"] = strconv.FormatUint(c.summaryMessage.TotalFilesProcessed, 10)
	(*data)["backup.total_bytes_processed"] = strconv.FormatUint(c.summaryMessage.TotalBytesProcessed, 10)
	(*data)["backup.time_taken"] = strconv.FormatFloat(c.summaryMessage.TimeTaken, 'f', 2, 64)
}
