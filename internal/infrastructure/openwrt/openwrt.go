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
	"sync/atomic"
	"time"
	"wg-monitor/internal/infrastructure/logger"
	"wg-monitor/internal/infrastructure/models"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

var (
	ErrWillNeverPing = errors.New("this interface will never ping due to it's configuration")
	errTimeout       = errors.New("ping process timed out")
)

var pingSeq uint32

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
		lat, err := pingViaIface(iface.Name, host, time.Second*5)
		ch <- result{lat, err}
	}()

	select {
	case r := <-ch:
		if r.err != nil {
			o.logger.Error("ping error on %s: %v", iface.Name, r.err)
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

func pingViaIface(ifaceName string, host string, timeout time.Duration) (time.Duration, error) {
	dst, err := net.ResolveIPAddr("ip4", host)
	if err != nil {
		return 0, fmt.Errorf("resolve host: %w", err)
	}

	ifi, err := net.InterfaceByName(ifaceName)
	if err != nil {
		return 0, fmt.Errorf("interface not found: %w", err)
	}

	pc, err := net.ListenPacket("ip4:icmp", "0.0.0.0")
	if err != nil {
		return 0, fmt.Errorf("listen: %w", err)
	}
	defer pc.Close()

	p := ipv4.NewPacketConn(pc)

	if err := p.SetControlMessage(ipv4.FlagInterface, true); err != nil {
		return 0, fmt.Errorf("set control message: %w", err)
	}

	id := os.Getpid() & 0xffff
	seq := int(atomic.AddUint32(&pingSeq, 1)) & 0xffff

	msg := icmp.Message{
		Type: ipv4.ICMPTypeEcho,
		Code: 0,
		Body: &icmp.Echo{
			ID:   id,
			Seq:  seq,
			Data: []byte("wg-monitor"),
		},
	}
	msgBytes, err := msg.Marshal(nil)
	if err != nil {
		return 0, fmt.Errorf("marshal: %w", err)
	}

	cm := ipv4.ControlMessage{
		IfIndex: ifi.Index,
	}

	start := time.Now()

	_, err = p.WriteTo(msgBytes, &cm, dst)
	if err != nil {
		if strings.Contains(err.Error(), "required key not available") {
			return 0, ErrWillNeverPing
		}

		return 0, fmt.Errorf("send: %w", err)
	}

	p.SetReadDeadline(time.Now().Add(timeout))
	reply := make([]byte, 1500)

	for {
		n, recvCm, peer, err := p.ReadFrom(reply)
		if err != nil {
			return 0, fmt.Errorf("timeout: no reply from %s", host)
		}

		if recvCm != nil && recvCm.IfIndex != ifi.Index {
			continue
		}

		parsed, err := icmp.ParseMessage(1, reply[:n])
		if err != nil {
			continue
		}

		if parsed.Type != ipv4.ICMPTypeEchoReply {
			continue
		}

		echo, ok := parsed.Body.(*icmp.Echo)
		if !ok || echo.ID != id || echo.Seq != seq {
			continue
		}

		if peer.String() != dst.String() {
			continue
		}

		return time.Since(start), nil
	}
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
