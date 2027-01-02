package main

import (
	"c0dermo/backup-samurai/config"
	"c0dermo/backup-samurai/handlers"
	"c0dermo/backup-samurai/lib"
	"c0dermo/backup-samurai/notifiers"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/rs/zerolog/log"
	flag "github.com/spf13/pflag"
)

type CliFlags struct {
	Verbose        bool
	ForceExecution bool
	ConfigFile     string
	LogTarget      string
	NoUpdateCheck  bool
	Handlers       []string
}

func buildFlags() CliFlags {
	flags := CliFlags{
		Verbose:        false,
		ForceExecution: false,
		ConfigFile:     "./config.toml",
		LogTarget:      "-",
		NoUpdateCheck:  false,
		Handlers:       []string{},
	}

	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Backup Samurai - backup orchestration tool")
		fmt.Fprintln(os.Stderr, "Command line flags:")
		flag.PrintDefaults()
	}

	flag.BoolVar(&flags.NoUpdateCheck, "no-update", false, "disable update checking")
	flag.BoolVarP(&flags.Verbose, "verbose", "v", false, "enable verbose logging")
	flag.BoolVarP(&flags.ForceExecution, "force-execution", "f", false, "force execution, even if cron schedule is too recent")
	flag.StringVarP(&flags.ConfigFile, "config", "c", "./config.toml", "path to config file")
	flag.StringVarP(&flags.LogTarget, "log-file", "l", "-", "file to log to. use - to log to stdout")
	flag.StringSliceVar(&flags.Handlers, "handler", []string{}, "handlers to run. keep empty to run every handler")

	flag.Parse()

	return flags
}

func main() {
	flags := buildFlags()
	samuraiLogging := lib.InitializeLogging(flags.Verbose, flags.LogTarget)
	defer samuraiLogging.Cleanup()

	log.Info().Msgf("Running %s", lib.BuildVersion())

	var err error
	newer_version := ""

	if !flags.NoUpdateCheck {
		newer_version, err = lib.CheckForUpdate()
		if err != nil {
			log.Err(err).Msg("An error occured while checking for updates")
		} else if newer_version != "" {
			log.Info().Msgf("A newer version of backup-samurai is available: %s", newer_version)
		}
	}

	var tomlConf config.SamuraiConfig
	meta, err := toml.DecodeFile(flags.ConfigFile, &tomlConf)
	if err != nil {
		log.Err(err).Str("file", flags.ConfigFile).Msg("An error occured while decoding")
		return
	}

	scheduler, s_err := lib.ReadSchedule()
	if s_err != nil {
		log.Warn().Err(s_err).Msg("The scheduler encountered an error. Cron scheduling will not be available.")
	}

	if tomlConf.CronSchedule != "" {
		if !scheduler.ShouldRunAgain(tomlConf.CronSchedule, "root") {
			if flags.ForceExecution {
				log.Info().Msg("Last execution is too short ago according to cron schedule, but we're forcing the execution.")
			} else {
				log.Warn().Msg("Last execution is too short ago, according to cron schedule. Aborting.")
				return
			}
		}
	}

	successfulSteps := make(map[string]map[string]string, 0)
	var failedSteps []string
	var skippedSteps []string
	var ignoredFails []string

	if len(flags.Handlers) != 0 {
		log.Debug().Strs("handlers", flags.Handlers).Msg("Only running handlers:")
	}

	for _, n := range meta.Keys() {
		if strings.Count(n.String(), ".") == 2 && len(flags.Handlers) != 0 {
			var name = strings.Split(n.String(), ".")[2]
			if !slices.Contains(flags.Handlers, name) {
				log.Warn().Str("name", name).Msg("Skipping handler")
				skippedSteps = append(skippedSteps, n.String())
				continue
			} else {
				log.Debug().Str("name", name).Msg("Handler explicitly named, executing.")
			}
		}

		if strings.HasPrefix(n.String(), "handler.") && strings.Count(n.String(), ".") == 2 {
			log.Info().Msgf("Beginning execution of handler %s", n.String())
			handler, baseCfg := handlers.GetConfigByKey(&tomlConf.Handler, n.String())
			if handler == nil {
				log.Error().Msgf("Could not find handler for %s", n)
			}
			if baseCfg.CronSchedule != "" {
				if !scheduler.ShouldRunAgain(baseCfg.CronSchedule, n.String()) {
					if flags.ForceExecution {
						log.Info().Msgf("Last execution of %s is too short ago, according to handler cron schedule, but we're forcing the execution.", n.String())
					} else {
						log.Warn().Msgf("Last execution of %s is too short ago, according to handler cron schedule. Skipping handler.", n.String())
						skippedSteps = append(skippedSteps, n.String())
						continue
					}
				}
			}
			if baseCfg.Skip {
				log.Info().Msg("Handler skipped as configured.")
				skippedSteps = append(skippedSteps, n.String())
				continue
			}
			err = handler.ValidateConfig()
			if err != nil {
				log.Err(err).Type("errorType", err).Msgf("Config for %s is invalid: ", n.String())
			}

			err, data := handler.Execute()
			if err != nil {
				if baseCfg.IgnoreFail {
					log.Info().Type("errorType", err).Msgf("An error occured but was ignored while handling %s:", n.String())
					ignoredFails = append(ignoredFails, n.String())
				}
				handledError := &lib.HandledHandlerError{}
				if errors.As(err, &handledError) {
					log.Error().Msgf("An error occured while handling %s: %s", n.String(), handledError.Message)
				} else {
					log.Err(err).Type("errorType", err).Msgf("An error occurred while handling %s:", n.String())
				}
				failedSteps = append(failedSteps, n.String())
			} else {
				successfulSteps[n.String()] = data
				if baseCfg.CronSchedule != "" {
					scheduler.UpdateLastExecution(n.String())
				}
				log.Info().Msgf("Successfully executed %s", n)
			}
		}

		if strings.HasPrefix(n.String(), "notifier.") && strings.Count(n.String(), ".") == 2 {
			log.Info().Msgf("Beginning execution of notifier %s", n)
			notifier := notifiers.GetConfigByKey(&tomlConf.Notifier, n.String(), "notifier")
			if notifier == nil {
				log.Error().Msgf("Could not find notifier for %s", n)
			}
			if len(failedSteps) > 0 {
				notifier.SendFailure(successfulSteps, failedSteps, skippedSteps, ignoredFails)
			} else {
				notifier.SendSuccess(successfulSteps, skippedSteps, ignoredFails)
			}
			log.Info().Msgf("Successfully executed %s", n)
		}

		if strings.HasPrefix(n.String(), "updatenotifier.") && strings.Count(n.String(), ".") == 2 {
			if newer_version == "" {
				log.Debug().Str("updatenotifier", n.String()).Msg("Skipping update notifier, due to no newer version available")
				continue
			}
			log.Info().Msgf("Beginning execution of update notifier %s", n)
			notifier := notifiers.GetConfigByKey(&tomlConf.UpdateNotifier, n.String(), "updatenotifier")
			if notifier == nil {
				log.Error().Msgf("Could not find updatenotifier for %s", n)
			}
			notifier.SendUpdateAvailable(lib.BuildVersion(), newer_version)
			log.Info().Msgf("Successfully executed %s", n)
		}
	}

	scheduler.UpdateLastExecution("root")
}
