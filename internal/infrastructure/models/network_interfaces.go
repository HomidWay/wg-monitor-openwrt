package models

import "time"

type NetworkInterfaceModel struct {
	Name        string
	CommandName string
	Gateway     string
	Status      InterfaceStatusModel
}

type InterfaceStatusModel struct {
	Up        bool   `json:"up"`
	Pending   bool   `json:"pending"`
	Available bool   `json:"available"`
	Autostart bool   `json:"autostart"`
	Uptime    int    `json:"uptime"`
	Proto     string `json:"proto"`
}

type PingResultModel struct {
	Success      bool
	ResponseTime time.Duration
	ResultText   string
	Error        error
}
