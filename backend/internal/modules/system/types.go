// Package system exposes runtime health, capability policies, LAN/Public network discovery, and public categories.
package system

import (
	"net"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

// AccessPolicy aliases the shared platform access policy contract.
type AccessPolicy = contracts.AccessPolicy

// RoleCapabilities aliases the shared per-role capability mapping.
type RoleCapabilities = contracts.RoleCapabilities

// RolePermissions aliases the shared capability flags for a role.
type RolePermissions = contracts.RolePermissions

// NetAddrProvider returns local host IP addresses for LAN URL auto-detection.
type NetAddrProvider func() ([]net.IP, error)

// NetworkInfo describes how players and QR codes should construct join URLs.
type NetworkInfo struct {
	NetworkMode             string `json:"networkMode"`
	JoinBaseURL             string `json:"joinBaseUrl"`
	NeedsHostIPConfirmation bool   `json:"needsHostIpConfirmation"`
	HostIP                  string `json:"hostIp,omitempty"`
	Port                    int    `json:"port,omitempty"`
	WANEnabled              bool   `json:"wanEnabled"`
	ClientIsPrivateLAN      bool   `json:"clientIsPrivateLan"`
	LANBaseURL              string `json:"lanBaseUrl,omitempty"`
	PublicBaseURL           string `json:"publicBaseUrl,omitempty"`
}

// CategoryDTO represents an active quiz category exposed to public clients.
type CategoryDTO struct {
	ID          uuid.UUID `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	OrderIndex  int32     `json:"orderIndex"`
}

// HealthStatus summarizes PostgreSQL and Redis readiness.
type HealthStatus struct {
	Status   string `json:"status"`
	Postgres string `json:"postgres"`
	Redis    string `json:"redis"`
}
