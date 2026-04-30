package openwrt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"
	"wg-monitor/internal/infrastructure/logger"
	"wg-monitor/internal/infrastructure/models"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

var (
	errWillNeverPing = errors.New("this interface will never ping due to it's configuration")
	errTimeout       = errors.New("ping process timed out")
)

type OpenWRT struct {
	logger logger.Logger
}

func NewOpenWRT(l logger.Logger) OpenWRT {
	return OpenWRT{logger: l}
}

func (o *OpenWRT) ListInterfaces() ([]models.NetworkInterfaceModel, error) {

	cmd := exec.Command("ubus", "list", "network.interface.*")

	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, err
	}

	interfaceStrings := strings.Split(string(output), "\n")

	interfaces := make([]models.NetworkInterfaceModel, 0, len(interfaceStrings))

	for _, ifaceStr := range interfaceStrings {
		if ifaceStr == "" {
			continue
		}

		parts := strings.Split(ifaceStr, ".")
		if len(parts) < 3 {
			continue
		}

		name := parts[2]

		iface := models.NetworkInterfaceModel{Name: name, CommandName: ifaceStr}

		iFaceStatus, err := o.getInterfaceData(iface)
		if err != nil {
			o.logger.Warning(fmt.Sprintf("failed to get data for %s with error: %s", iface.Name, err.Error()))
			continue
		}

		gateway := getIfaceIP(iface.Name)
		if len(gateway) == 0 {
			o.logger.Warning(fmt.Sprintf("failed to get gateway for %s gateway is empty", iface.Name))
			continue
		}

		iface.Gateway = gateway
		iface.Status = iFaceStatus

		interfaces = append(interfaces, iface)
	}

	return interfaces, nil
}

func (o *OpenWRT) getInterfaceData(iface models.NetworkInterfaceModel) (models.InterfaceStatusModel, error) {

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

func (o *OpenWRT) PingViaIface(ctx context.Context, iface models.NetworkInterfaceModel, host string) models.PingResultModel {
	type result struct {
		lat time.Duration
		err error
	}

	ch := make(chan result, 1)
	go func() {
		lat, err := pingViaIface(iface.Gateway, host)
		ch <- result{lat, err}
	}()

	select {
	case r := <-ch:
		if r.err != nil {
			o.logger.Error("ping error: %v", r.err)
			return models.PingResultModel{Success: false, Error: r.err, ResultText: r.err.Error()}
		}
		return models.PingResultModel{Success: true, ResponseTime: r.lat, ResultText: fmt.Sprintf("%s => %s", iface.Gateway, host)}
	case <-time.After(5 * time.Second):
		return models.PingResultModel{Success: false, Error: errTimeout, ResultText: "ping timed out"}
	case <-ctx.Done():
		return models.PingResultModel{Success: false, Error: ctx.Err(), ResultText: "ping cancelled"}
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

func pingViaIface(gateway string, host string) (time.Duration, error) {

	dst, err := net.ResolveIPAddr("ip4", host)
	if err != nil {
		return 0, err
	}

	conn, err := icmp.ListenPacket("ip4:icmp", gateway)
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	msg := icmp.Message{
		Type: ipv4.ICMPTypeEcho,
		Code: 0,
		Body: &icmp.Echo{
			ID:   os.Getpid() & 0xffff,
			Seq:  1,
			Data: []byte("ping"),
		},
	}
	msgBytes, err := msg.Marshal(nil)
	if err != nil {
		return 0, err
	}

	start := time.Now()
	if _, err := conn.WriteTo(msgBytes, dst); err != nil {
		return 0, err
	}

	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	reply := make([]byte, 1500)
	_, _, err = conn.ReadFrom(reply)
	if err != nil {
		return 0, fmt.Errorf("timeout: no reply")
	}

	return time.Since(start), nil
}

func getIfaceIP(name string) string {

	iface, err := net.InterfaceByName(name)
	if err != nil {
		return ""
	}

	addrs, err := iface.Addrs()
	if err != nil || len(addrs) == 0 {
		return ""
	}

	for _, addr := range addrs {
		if ipnet, ok := addr.(*net.IPNet); ok {
			if ip := ipnet.IP.To4(); ip != nil {
				return ip.String()
			}
		}
	}
	return ""
}
