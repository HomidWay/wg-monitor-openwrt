package monitor

import (
	"context"
	"fmt"
	"reflect"
	"runtime"
	"sync"
	"time"
	"wg-monitor/internal/domain"
	"wg-monitor/internal/infrastructure/models"
	"wg-monitor/internal/infrastructure/openwrt"
)

var maxWorkers = runtime.NumCPU() * 2

const maxFailCount = 12

type Monitor struct {
	openwrt openwrt.OpenWRT

	failCount  map[string]int
	restarting map[string]bool

	mu sync.Mutex
}

type processingTask struct {
	iface domain.NetworkInterface
	ping  domain.PingResult
}

func NewMonitor(openwrt openwrt.OpenWRT) Monitor {
	return Monitor{
		openwrt:    openwrt,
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

		ifaceData, err := m.openwrt.GetInterfaceData(iface)
		if err != nil {
			return err
		}

		domainIface := domain.NewNetworkInterface(
			iface.Name,
			iface.CommandName,
			ifaceData.Up,
			ifaceData.Pending,
			ifaceData.Available,
			ifaceData.Autostart,
			time.Duration(ifaceData.Uptime)*time.Second,
			domain.NetworkInterfaceProtocol(ifaceData.Proto),
		)

		if !domainIface.Protocol().IsValid() || !domainIface.IsAvailable() {
			continue
		}

		if !domainIface.IsUp() {
			fmt.Printf("Interface %s was down, attempted to start it\n", domainIface.Name())
			err := m.openwrt.StartInterface(iface)
			if err != nil {
				fmt.Printf("Error starting interface %s, it will be ignored: %v\n", domainIface.Name(), err)
			} else {
				fmt.Printf("Interface %s started successfully\n", domainIface.Name())
			}

		}

		activeInterfaces = append(activeInterfaces, domainIface)
	}

	pingResults := make([]<-chan processingTask, len(activeInterfaces))

	for i, iface := range activeInterfaces {

		ifaceModel := models.NetworkInterfaceModel{Name: iface.Name(), CommandName: iface.CommandName()}

		resultsChan, err := m.openwrt.PingViaIface(ctx, ifaceModel, "8.8.8.8", 5)
		if err != nil {
			return err
		}

		output := make(chan processingTask)

		go func(iface domain.NetworkInterface, results <-chan models.PingResultModel, output chan<- processingTask) {
			defer close(output)
			for pingResult := range results {
				output <- processingTask{iface: iface, ping: domain.NewPingResult(pingResult.Success, pingResult.ResponseTime, pingResult.ResultText, pingResult.Error)}
			}
		}(iface, resultsChan, output)

		pingResults[i] = output
	}

	combinedChan := fanIn(pingResults...)
	workerChans := fanOut(combinedChan, maxWorkers)

	var wg sync.WaitGroup

	for _, ch := range workerChans {
		wg.Add(1)
		go func(c <-chan processingTask) {
			defer wg.Done()
			m.process(c)
		}(ch)
	}

	wg.Wait()

	fmt.Println("Monitoring stopped")

	return nil
}

func (m *Monitor) process(input <-chan processingTask) {
	for task := range input {
		name := task.iface.Name()

		if task.ping.Success() {
			m.mu.Lock()
			m.failCount[name] = 0
			m.mu.Unlock()
			continue
		}

		m.mu.Lock()
		if m.restarting[name] {
			m.mu.Unlock()
			continue
		}
		m.failCount[name]++
		count := m.failCount[name]
		m.mu.Unlock()

		fmt.Printf("Interface %s has %d consecutive ping failures\n", name, count)

		if count >= maxFailCount {
			m.mu.Lock()
			m.restarting[name] = true
			m.mu.Unlock()

			fmt.Println("Restarting interface", name, "due to", count, "consecutive ping failures")
			modelIface := models.NetworkInterfaceModel{Name: name, CommandName: task.iface.CommandName()}

			if err := m.openwrt.StopInterface(modelIface); err != nil {
				fmt.Println("Failed to stop interface:", err)
				m.mu.Lock()
				m.restarting[name] = false
				m.mu.Unlock()
				continue
			}

			time.Sleep(5 * time.Second)

			if err := m.openwrt.StartInterface(modelIface); err != nil {
				fmt.Println("Failed to start interface:", err)
				m.mu.Lock()
				m.restarting[name] = false
				m.mu.Unlock()
				continue
			}

			m.mu.Lock()
			m.failCount[name] = 0
			m.restarting[name] = false
			m.mu.Unlock()

			fmt.Printf("Interface %s restarted successfully\n", name)
		}
	}
}

func fanIn(inputs ...<-chan processingTask) <-chan processingTask {
	out := make(chan processingTask)

	var wg sync.WaitGroup

	for _, ch := range inputs {
		wg.Add(1)
		go func(c <-chan processingTask) {
			defer wg.Done()
			for task := range c {
				out <- task
			}
		}(ch)
	}

	go func() {
		wg.Wait()
		close(out)
	}()

	return out
}

func fanOut(input <-chan processingTask, numWorkers int) []<-chan processingTask {
	outputs := make([]chan processingTask, numWorkers)

	for i := range outputs {
		outputs[i] = make(chan processingTask)
	}

	cases := make([]reflect.SelectCase, numWorkers)
	for i, ch := range outputs {
		cases[i] = reflect.SelectCase{
			Dir:  reflect.SelectSend,
			Chan: reflect.ValueOf(ch),
		}
	}

	go func() {
		defer func() {
			for _, ch := range outputs {
				close(ch)
			}
		}()

		for task := range input {
			for i := range cases {
				cases[i].Send = reflect.ValueOf(task)
			}

			reflect.Select(cases)
		}
	}()

	ret := make([]<-chan processingTask, numWorkers)
	for i := range outputs {
		ret[i] = outputs[i]
	}
	return ret
}
