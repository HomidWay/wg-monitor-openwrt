package main

import (
	"wg-monitor/internal/infrastructure/logger"
	"wg-monitor/internal/interfaces/cli"
)

func main() {
	logLevel := logger.LogLevelWarning

	syslogWriter := logger.NewStdLogger(logLevel)
	openwrtLogger, err := logger.NewOpenwrtLogger("wg-monitor", logLevel)
	if err != nil {
		syslogWriter.Error("Failed to initialize connection to openwrt's log daemon with error: %s", err.Error())
		return
	}

	multiLogger := logger.NewMultiLogger(syslogWriter, openwrtLogger)

	logger.Set(multiLogger)

	runner := cli.NewRunner(multiLogger)

	if err := runner.Run(); err != nil {
		logger.Error("Error running application: %v", err)
	}
}
