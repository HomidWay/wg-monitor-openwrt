package openwrt

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"wg-monitor/internal/infrastructure/models"
)

var (
	errWillNeverPing = errors.New("this interface will never ping due to it's configuration")
)

type OpenWRT struct{}

func NewOpenWRT() OpenWRT {
	return OpenWRT{}
}

func (o *OpenWRT) ListInterfaces() ([]models.NetworkInterfaceModel, error) {

	cmd := exec.Command("ubus", "list", "network.interface.*")

	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, err
	}

	interfaceStrings := strings.Split(string(output), "\n")

	interfaces := make([]models.NetworkInterfaceModel, 0, len(interfaceStrings))

	for _, iface := range interfaceStrings {
		if iface == "" {
			continue
		}

		parts := strings.Split(iface, ".")
		if len(parts) < 3 {
			continue
		}

		name := parts[2]

		interfaces = append(interfaces, models.NetworkInterfaceModel{Name: name, CommandName: iface})
	}

	return interfaces, nil
}

func (o *OpenWRT) GetInterfaceData(iface models.NetworkInterfaceModel) (models.InterfaceStatusModel, error) {

	cmd := exec.Command("ubus", "call", iface.CommandName, "status")

	output, err := cmd.CombinedOutput()
	if err != nil {
		return models.InterfaceStatusModel{}, err
	}

	var status models.InterfaceStatusModel
	if err := json.Unmarshal(output, &status); err != nil {
		return models.InterfaceStatusModel{}, err
	}

	return status, nil
}

func (o *OpenWRT) PingViaIface(ctx context.Context, iface models.NetworkInterfaceModel, host string, interval int) (<-chan models.PingResultModel, error) {
	resultChan := make(chan models.PingResultModel)

	go func() {
		defer close(resultChan)
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			err := o.runPingLoop(ctx, iface, host, interval, resultChan)
			if err != nil {
				if errors.Is(err, errWillNeverPing) {
					fmt.Printf("skipping: %s reason: %s\n", iface.Name, err)
					return
				}
				fmt.Println("ping loop error:", err)
			}

			fmt.Println("interface", iface.Name, "ping process exited, restarting")

			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}()

	return resultChan, nil
}

func (o *OpenWRT) runPingLoop(ctx context.Context, iface models.NetworkInterfaceModel, host string, interval int, resultChan chan<- models.PingResultModel) error {
	pingCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	cmd := exec.CommandContext(pingCtx, "ping", "-I", iface.Name, "-i", strconv.Itoa(interval), host)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start failed: %w", err)
	}

	var wg sync.WaitGroup
	wg.Add(2)

	pingSeen := make(chan models.PingResultModel, 1)

	finished := make(chan struct{})
	willNeverFinish := make(chan struct{})

	go func() {
		defer wg.Done()
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			line := scanner.Text()
			pingTime, err := parsePingTime(line)
			if err != nil {
				select {
				case pingSeen <- models.PingResultModel{Success: false, Error: fmt.Errorf("parse error: %v", err), ResultText: line}:
				default:
				}
				continue
			}
			select {
			case pingSeen <- models.PingResultModel{Success: true, ResponseTime: pingTime, ResultText: line}:
			default:
			}
		}
		cancel()
	}()

	go func() {
		defer wg.Done()
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			line := scanner.Text()

			if line == "ping: sendto: Required key not available" {
				willNeverFinish <- struct{}{}
			}

			select {
			case pingSeen <- models.PingResultModel{Success: false, Error: fmt.Errorf("ping error: %s", line), ResultText: line}:
			default:
			}
		}
		cancel()
	}()

	ticker := time.NewTicker(time.Duration(interval) * time.Second)
	defer ticker.Stop()

	go func() {
		for {
			select {
			case <-pingCtx.Done():
				return
			case <-ticker.C:
				select {
				case pingResult := <-pingSeen:
					resultChan <- pingResult
				default:
					resultChan <- models.PingResultModel{
						Success:    false,
						Error:      fmt.Errorf("no ping result received within interval"),
						ResultText: "Timeout",
					}
				}
			}
		}
	}()

	go func() {
		wg.Wait()
		cmd.Wait()

		finished <- struct{}{}
	}()

	select {
	case <-finished:
		return nil
	case <-willNeverFinish:
		cancel()
		return errWillNeverPing
	}
}

func (o *OpenWRT) StopInterface(iface models.NetworkInterfaceModel) error {
	cmd := exec.Command("ifdown", iface.Name)
	return cmd.Run()
}

func (o *OpenWRT) StartInterface(iface models.NetworkInterfaceModel) error {
	cmd := exec.Command("ifup", iface.Name)
	return cmd.Run()
}

func parsePingTime(line string) (time.Duration, error) {
	re := regexp.MustCompile(`time=(\d+\.?\d*)\s*ms`)
	matches := re.FindStringSubmatch(line)
	if len(matches) < 2 {
		return 0, nil
	}

	ms, err := strconv.ParseFloat(matches[1], 64)
	if err != nil {
		return 0, err
	}

	return time.Duration(ms * 1e6), nil
}
