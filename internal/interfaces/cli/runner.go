package cli

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"wg-monitor/internal/application/monitor"
	"wg-monitor/internal/infrastructure/logger"
	"wg-monitor/internal/infrastructure/openwrt"
)

type Runner struct {
	logger logger.Logger
}

func NewRunner(logger logger.Logger) *Runner {
	return &Runner{logger: logger}
}

func (r *Runner) Run() error {
	ctx, cancel := context.WithCancel(context.Background())
	openwrtClient := openwrt.NewOpenWRT(r.logger)

	monitor := monitor.NewMonitor(openwrtClient, r.logger)

	go func() {
		err := monitor.Start(ctx)

		if err != nil {
			r.logger.Error("Error starting monitor: %v", err)
		}

		r.logger.Info("Monitor started.")

		cancel()
	}()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		for {
			select {
			case sig := <-sigChan:
				switch sig {
				case syscall.SIGINT:
					// SIGINT is typically from Ctrl+C - user-initiated, full shutdown
					r.logger.Info("Received SIGINT (Ctrl+C). Initiating full shutdown...")
					cancel()
				case syscall.SIGTERM:
					// SIGTERM is from system (e.g. init system) - graceful shutdown
					r.logger.Info("Received SIGTERM. Initiating graceful shutdown...")
					cancel()
				default:
					r.logger.Warning("Received unexpected signal: %v. Ignoring.", sig)
				}
			case <-ctx.Done():
				return
			}

		}
	}()

	<-ctx.Done()

	r.logger.Info("Monitor context cancelled, waiting for cleanup...")

	r.logger.Info("Shutdown complete.")

	return nil
}
