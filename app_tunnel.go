package main

import (
	"AHaSSHTools/internal/tunnel"
)

// StartTunnel 启动一条独立隧道（不打开终端）。
func (a *App) StartTunnel(tunnelID string) error {
	if a.tunnelService == nil {
		return errTunnelUnavailable
	}
	return a.tunnelService.Start(tunnelID)
}

// StopTunnel 停止隧道并释放端口。
func (a *App) StopTunnel(tunnelID string) error {
	if a.tunnelService == nil {
		return errTunnelUnavailable
	}
	return a.tunnelService.Stop(tunnelID)
}

// StartTunnelRule 启动隧道中的单条规则。
func (a *App) StartTunnelRule(tunnelID, ruleID string) error {
	if a.tunnelService == nil {
		return errTunnelUnavailable
	}
	return a.tunnelService.StartRule(tunnelID, ruleID)
}

// StopTunnelRule 停止隧道中的单条规则。
func (a *App) StopTunnelRule(tunnelID, ruleID string) error {
	if a.tunnelService == nil {
		return errTunnelUnavailable
	}
	return a.tunnelService.StopRule(tunnelID, ruleID)
}

// GetTunnelStatus 返回隧道与各规则状态。
func (a *App) GetTunnelStatus(tunnelID string) (tunnel.TunnelState, error) {
	if a.tunnelService == nil {
		return tunnel.TunnelState{}, errTunnelUnavailable
	}
	return a.tunnelService.Status(tunnelID)
}

var errTunnelUnavailable = tunnelUnavailableError{}

type tunnelUnavailableError struct{}

func (tunnelUnavailableError) Error() string { return "隧道功能不可用" }
