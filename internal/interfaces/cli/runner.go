package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"wg-monitor/internal/application/monitor"
	"wg-monitor/internal/infrastructure/openwrt"
)

type Runner struct{}

func NewRunner() Runner {
	return Runner{}
}

func (r *Runner) Run() error {

	ctx, cancel := context.WithCancel(context.Background())
	openwrtClient := openwrt.NewOpenWRT()

	monitor := monitor.NewMonitor(openwrtClient)

	go func() {
		err := monitor.Start(ctx)

		if err != nil {
			fmt.Println("Error starting monitor:", err)
		}

		cancel()
	}()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		sig := <-sigChan
		fmt.Printf("Received signal: %v. Starting graceful shutdown...\n", sig)

		cancel()
	}()

	<-ctx.Done()

	fmt.Println("Shutdown complete.")

	return nil
}
