package domain

import "time"

type NetworkInterfaceProtocol string

const (
	NetworkInterfaceProtocolWG  = "wireguard"
	NetworkInterfaceProtocolAWG = "amneziawg"
)

func (np NetworkInterfaceProtocol) IsValid() bool {
	switch np {
	case NetworkInterfaceProtocolWG, NetworkInterfaceProtocolAWG:
		return true
	default:
		return false
	}
}

type NetworkInterface struct {
	name        string
	commandName string
	gateway     string
	isUp        bool
	isPending   bool
	isAvailable bool
	isAutostart bool
	uptime      time.Duration
	protocol    NetworkInterfaceProtocol
}

func NewNetworkInterface(name string, commandName string, gateway string, isUp bool, isPending bool, isAvailable bool, isAutostart bool, uptime time.Duration, protocol NetworkInterfaceProtocol) NetworkInterface {
	return NetworkInterface{name: name, commandName: commandName, gateway: gateway, isUp: isUp, isPending: isPending, isAvailable: isAvailable, isAutostart: isAutostart, uptime: uptime, protocol: protocol}
}

func (ni *NetworkInterface) Name() string {
	return ni.name
}

func (ni *NetworkInterface) CommandName() string {
	return ni.commandName
}

func (ni *NetworkInterface) Gateway() string {
	return ni.gateway
}

func (ni *NetworkInterface) IsUp() bool {
	return ni.isUp
}

func (ni *NetworkInterface) IsPending() bool {
	return ni.isPending
}

func (ni *NetworkInterface) IsAvailable() bool {
	return ni.isAvailable
}

func (ni *NetworkInterface) IsAutostart() bool {
	return ni.isAutostart
}

func (ni *NetworkInterface) Uptime() time.Duration {
	return ni.uptime
}

func (ni *NetworkInterface) Protocol() NetworkInterfaceProtocol {
	return ni.protocol
}

type PingResult struct {
	success      bool
	responseTime time.Duration
	resultText   string
	err          error
}

func NewPingResult(success bool, responseTime time.Duration, resultText string, err error) PingResult {
	return PingResult{success: success, responseTime: responseTime, resultText: resultText, err: err}
}

func (pr *PingResult) Success() bool {
	return pr.success
}

func (pr *PingResult) ResponseTime() time.Duration {
	return pr.responseTime
}

func (pr *PingResult) ResultText() string {
	return pr.resultText
}

func (pr *PingResult) Error() error {
	return pr.err
}
