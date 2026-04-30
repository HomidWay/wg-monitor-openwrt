package monitor

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"time"
	"wg-monitor/internal/domain"
	"wg-monitor/internal/infrastructure/logger"
	"wg-monitor/internal/infrastructure/models"
	"wg-monitor/internal/infrastructure/openwrt"
	"wg-monitor/pkg/workerpool"
)

var maxWorkers = runtime.NumCPU() * 2

const maxFailCount = 12

type Monitor struct {
	openwrt openwrt.OpenWRT
	logger  logger.Logger

	failCount  map[string]int
	restarting map[string]bool

	mu sync.Mutex
}

type processingTask struct {
	iface domain.NetworkInterface
	ping  domain.PingResult
}

func NewMonitor(openwrt openwrt.OpenWRT, logger logger.Logger) Monitor {
	return Monitor{
		openwrt:    openwrt,
		logger:     logger,
		failCount:  make(map[string]int),
		restarting: make(map[string]bool),
	}
}

func (m *Monitor) Start(ctx context.Context) error {
	interfaces, err := m.openwrt.ListInterfaces()
	if err != nil {
		return err
	}

	activeInterfaces := make([]domain.NetworkInterface, 0, len(interfaces))

	for _, iface := range interfaces {

		domainIface := domain.NewNetworkInterface(
			iface.Name,
			iface.CommandName,
			iface.Gateway,
			iface.Status.Up,
			iface.Status.Pending,
			iface.Status.Available,
			iface.Status.Autostart,
			time.Duration(iface.Status.Uptime)*time.Second,
			domain.NetworkInterfaceProtocol(iface.Status.Proto),
		)

		if !domainIface.Protocol().IsValid() || !domainIface.IsAvailable() {
			continue
		}

		if !domainIface.IsUp() {
			m.logger.Info("Interface %s was down, attempted to start it", domainIface.Name())
			err := m.openwrt.StartInterface(iface)
			if err != nil {
				m.logger.Error("Error starting interface %s, it will be ignored: %v", domainIface.Name(), err)

			} else {
				m.logger.Info("Interface %s started successfully", domainIface.Name())
			}
		}

		m.logger.Info("Monitoring interface: %s (Protocol: %s, Gateway: %s)", domainIface.Name(), domainIface.Protocol(), domainIface.Gateway())

		activeInterfaces = append(activeInterfaces, domainIface)
	}

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	tickerBroadcast := make(chan struct{}, len(activeInterfaces))

	go func() {
		for {
			select {
			case <-ticker.C:
				for range activeInterfaces {
					select {
					case tickerBroadcast <- struct{}{}:
					default:
					}
				}
			case <-ctx.Done():
				return
			}
		}
	}()

	wp := workerpool.New(maxWorkers, m.process)

	for _, iface := range activeInterfaces {

		ifaceModel := models.NetworkInterfaceModel{
			Name:        iface.Name(),
			CommandName: iface.CommandName(),
			Gateway:     iface.Gateway(),
			Status: models.InterfaceStatusModel{
				Up:        iface.IsUp(),
				Pending:   iface.IsPending(),
				Available: iface.IsAvailable(),
				Autostart: iface.IsAutostart(),
				Uptime:    int(iface.Uptime().Seconds()),
				Proto:     string(iface.Protocol()),
			},
		}

		go func(iface domain.NetworkInterface) {
			for {
				select {
				case <-tickerBroadcast:
					result := m.openwrt.PingViaIface(ctx, ifaceModel, "8.8.8.8")

					if errors.Is(result.Error, openwrt.ErrWillNeverPing) {
						m.logger.Warning("Interface %s cannot ping the target host due to configuration issues. Skipping further monitoring.", iface.Name())
						return
					}

					err := wp.Submit(processingTask{iface: iface, ping: domain.NewPingResult(result.Success, result.ResponseTime, result.ResultText, result.Error)})
					if err != nil {
						m.logger.Error("Failed to submit ping result for interface %s: %v", iface.Name(), err)
					}
				case <-ctx.Done():
					return
				}
			}
		}(iface)
	}

	select {
	case err := <-wp.Wait():
		m.logger.Info("All workers completed: %v", err)
	case <-ctx.Done():
		wp.Close()
		m.logger.Info("Context cancelled, shutting down workers...")
	}

	m.logger.Info("Monitoring stopped")

	return nil
}

func (m *Monitor) process(task processingTask) {

	m.logger.Debug("Processing ping result for interface %s: success=%t, responseTime=%v, resultText=%s, error=%v",
		task.iface.Name(), task.ping.Success(), task.ping.ResponseTime(), task.ping.ResultText(), task.ping.Error())

	name := task.iface.Name()

	if task.ping.Success() {
		m.mu.Lock()
		m.failCount[name] = 0
		m.mu.Unlock()
		return
	}

	m.mu.Lock()
	if m.restarting[name] {
		m.mu.Unlock()
		return
	}
	m.failCount[name]++
	count := m.failCount[name]
	m.mu.Unlock()

	m.logger.Warning("Interface %s has %d consecutive ping failures", name, count)

	if count >= maxFailCount {
		m.mu.Lock()
		m.restarting[name] = true
		m.mu.Unlock()

		m.logger.Warning("Restarting interface %s due to %d consecutive ping failures", name, count)
		modelIface := models.NetworkInterfaceModel{Name: name, CommandName: task.iface.CommandName()}

		if err := m.openwrt.StopInterface(modelIface); err != nil {
			m.logger.Error("Failed to stop interface %s: %v", name, err)
			m.mu.Lock()
			m.restarting[name] = false
			m.mu.Unlock()
			return
		}

		time.Sleep(5 * time.Second)

		if err := m.openwrt.StartInterface(modelIface); err != nil {
			m.logger.Error("Failed to start interface %s: %v", name, err)
			m.mu.Lock()
			m.restarting[name] = false
			m.mu.Unlock()
			return
		}

		m.mu.Lock()
		m.failCount[name] = 0
		m.restarting[name] = false
		m.mu.Unlock()

		m.logger.Info("Interface %s restarted successfully", name)
	}
}
