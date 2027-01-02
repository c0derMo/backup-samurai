package handlers

import (
	"c0dermo/backup-samurai/config"
	"c0dermo/backup-samurai/handlers/restic"
	"errors"
	"os/exec"
	"strconv"

	"github.com/rs/zerolog"
)

type ResticHandler struct {
	config config.SamuariResticHandler
	logger zerolog.Logger
}

func NewResticHandler(config config.SamuariResticHandler, logger zerolog.Logger) *ResticHandler {
	handler := ResticHandler{
		config: config,
		logger: logger,
	}
	return &handler
}

func (handler ResticHandler) Execute() (error, map[string]string) {
	handler.logger.Debug().Msg("Starting execution")
	data := make(map[string]string, 0)

	binary := "restic"
	if handler.config.Binary != "" {
		binary = handler.config.Binary
	}

	var command_options []string
	command_options = append(command_options, "--json")
	command_options = append(command_options, "-r", handler.config.Repository)
	command_options = append(command_options, "--password-file", handler.config.PasswordFile)

	// Testing repository
	test_arguments := append(command_options, "cat", "config")
	test_command := exec.Command(binary, test_arguments...)
	restic_test_command := restic.NewResticTestCommand(test_command, &handler.logger)

	err := restic_test_command.Run()
	if err != nil {
		return err, make(map[string]string, 0)
	}
	if !restic_test_command.Success() || (restic_test_command.RequiresInitialization() && !handler.config.Init) {
		return restic_test_command.GetError(), make(map[string]string, 0)
	}

	// Init
	if restic_test_command.RequiresInitialization() {
		init_arguments := append(command_options, "init")
		init_command := exec.Command(binary, init_arguments...)
		restic_init_command := restic.NewResticCommand(init_command, &handler.logger, "init")
		err := restic_init_command.Run()
		if err != nil {
			return err, make(map[string]string, 0)
		}
		if !restic_init_command.Success() {
			return restic_init_command.AsHandledError(), make(map[string]string, 0)
		}
	}

	// Backup
	if handler.config.Backup.RunBackup {
		backup_arguments := append(command_options, "backup")
		for _, inc := range handler.config.Backup.Include {
			backup_arguments = append(backup_arguments, inc)
		}
		for _, exc := range handler.config.Backup.Exclude {
			backup_arguments = append(backup_arguments, "--exclude", exc)
		}
		backup_command := exec.Command(binary, backup_arguments...)
		restic_backup_command := restic.NewResticBackupCommand(backup_command, &handler.logger, handler.config.Backup.ShowProgress)

		err := restic_backup_command.Run()
		if err != nil {
			return err, make(map[string]string, 0)
		}
		if restic_backup_command.Success() {
			restic_backup_command.AddSuccessData(&data)
		} else {
			return restic_backup_command.AsHandledError(), make(map[string]string, 0)
		}
	}

	// Forget
	if handler.config.Forget.RunForget {
		forget_arguments := append(command_options, "forget")
		if handler.config.Forget.KeepLast > 0 {
			forget_arguments = append(forget_arguments, "--keep-last", strconv.Itoa(handler.config.Forget.KeepLast))
		}
		if handler.config.Forget.KeepHourly > 0 {
			forget_arguments = append(forget_arguments, "--keep-hourly", strconv.Itoa(handler.config.Forget.KeepHourly))
		}
		if handler.config.Forget.KeepDaily > 0 {
			forget_arguments = append(forget_arguments, "--keep-daily", strconv.Itoa(handler.config.Forget.KeepDaily))
		}
		if handler.config.Forget.KeepWeekly > 0 {
			forget_arguments = append(forget_arguments, "--keep-weekly", strconv.Itoa(handler.config.Forget.KeepWeekly))
		}
		if handler.config.Forget.KeepMonthly > 0 {
			forget_arguments = append(forget_arguments, "--keep-monthly", strconv.Itoa(handler.config.Forget.KeepMonthly))
		}
		if handler.config.Forget.KeepYearly > 0 {
			forget_arguments = append(forget_arguments, "--keep-yearly", strconv.Itoa(handler.config.Forget.KeepYearly))
		}
		if handler.config.Forget.DryRun {
			forget_arguments = append(forget_arguments, "--dry-run")
		}

		forget_command := exec.Command(binary, forget_arguments...)
		restic_forget_command := restic.NewResticForgetCommand(forget_command, &handler.logger)

		err := restic_forget_command.Run()
		if err != nil {
			return err, make(map[string]string, 0)
		}
		if restic_forget_command.Success() {
			data["forget.snapshots_kept"] = strconv.Itoa(restic_forget_command.Keep)
			data["forget.snapshots_removed"] = strconv.Itoa(restic_forget_command.Remove)
		} else {
			return restic_forget_command.AsHandledError(), make(map[string]string, 0)
		}
	}

	// Prune
	if handler.config.RunPrune {
		prune_arguments := append(command_options, "prune")
		prune_command := exec.Command(binary, prune_arguments...)
		restic_prune_command := restic.NewResticCommand(prune_command, &handler.logger, "prune")
		err := restic_prune_command.Run()
		if err != nil {
			return err, make(map[string]string, 0)
		}
		if !restic_prune_command.Success() {
			return restic_prune_command.AsHandledError(), make(map[string]string, 0)
		}
	}

	// Check
	if handler.config.RunCheck {
		check_arguments := append(command_options, "check")
		check_command := exec.Command(binary, check_arguments...)
		restic_check_command := restic.NewResticCheckCommand(check_command, &handler.logger)
		err := restic_check_command.Run()
		if err != nil {
			return err, make(map[string]string, 0)
		}
		if restic_check_command.Success() {
			restic_check_command.AddSuccessData(&data)
		} else {
			return restic_check_command.AsHandledError(), make(map[string]string, 0)
		}
	}

	return nil, data
}

func (handler ResticHandler) ValidateConfig() error {
	if handler.config.Repository == "" {
		return errors.New("restic repository must be set")
	}
	if handler.config.PasswordFile == "" {
		return errors.New("restic password file must be set")
	}
	return nil
}
