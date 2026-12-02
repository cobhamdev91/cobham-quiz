package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	goredis "github.com/redis/go-redis/v9"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

const (
	policyCacheKey = "system:access_policy"
	policyCacheTTL = 5 * time.Minute
)

// DBPinger verifies database reachability.
type DBPinger interface {
	// Ping checks connectivity to PostgreSQL.
	Ping(ctx context.Context) error
}

// Service implements system health, policy caching, network discovery, and public catalog reads.
type Service struct {
	cfg          config.Config
	q            *sqlcgen.Queries
	db           DBPinger
	rdb          *goredis.Client
	addrProvider NetAddrProvider
}

// NewService constructs a system Service with optional Redis caching and custom interface enumeration.
func NewService(
	cfg config.Config,
	q *sqlcgen.Queries,
	db DBPinger,
	rdb *goredis.Client,
	addrProvider NetAddrProvider,
) *Service {
	if addrProvider == nil {
		addrProvider = defaultNetAddrProvider
	}
	return &Service{
		cfg:          cfg,
		q:            q,
		db:           db,
		rdb:          rdb,
		addrProvider: addrProvider,
	}
}

// Capabilities loads the live AccessPolicy from Redis cache or PostgreSQL fallback.
func (s *Service) Capabilities(ctx context.Context) (AccessPolicy, error) {
	if s.rdb != nil {
		if raw, err := s.rdb.Get(ctx, policyCacheKey).Bytes(); err == nil && len(raw) > 0 {
			var cached AccessPolicy
			if jsonErr := json.Unmarshal(raw, &cached); jsonErr == nil {
				return cached, nil
			}
		}
	}

	if s.q == nil {
		return contracts.DefaultAccessPolicy(), nil
	}

	row, err := s.q.GetSystemSetting(ctx, contracts.SystemSettingAccessPolicyKey)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return contracts.DefaultAccessPolicy(), nil
		}
		return AccessPolicy{}, apperr.Internal(err)
	}

	var policy AccessPolicy
	if err := json.Unmarshal(row.Value, &policy); err != nil {
		return AccessPolicy{}, apperr.Internal(fmt.Errorf("unmarshal access_policy: %w", err))
	}

	if s.rdb != nil {
		if encoded, err := json.Marshal(policy); err == nil {
			_ = s.rdb.Set(ctx, policyCacheKey, encoded, policyCacheTTL).Err()
		}
	}
	return policy, nil
}

// InvalidatePolicyCache clears the cached AccessPolicy entry in Redis.
func (s *Service) InvalidatePolicyCache(ctx context.Context) error {
	if s.rdb == nil {
		return nil
	}
	if err := s.rdb.Del(ctx, policyCacheKey).Err(); err != nil {
		return apperr.Internal(fmt.Errorf("invalidate policy cache: %w", err))
	}
	return nil
}

// NetworkInfo computes LAN/Public/Hybrid join base URLs and flags Docker bridge fallback when needed.
func (s *Service) NetworkInfo() NetworkInfo {
	return s.NetworkInfoForClient(true)
}

// NetworkInfoForClient returns network discovery metadata annotated with whether the requesting client is inside LAN.
func (s *Service) NetworkInfoForClient(isPrivateLAN bool) NetworkInfo {
	if s.cfg.NetworkMode == config.NetworkModePublic {
		pubBase := strings.TrimRight(s.cfg.PublicBaseURL, "/")
		return NetworkInfo{
			NetworkMode:             config.NetworkModePublic,
			JoinBaseURL:             pubBase,
			NeedsHostIPConfirmation: false,
			WANEnabled:              true,
			ClientIsPrivateLAN:      isPrivateLAN,
			PublicBaseURL:           pubBase,
		}
	}

	port := s.cfg.ProxyPort
	if port <= 0 {
		port = 80
	}

	lanHostIP := strings.TrimSpace(s.cfg.LANHostIP)
	lanBaseURL := ""
	needsHostConfirm := false
	if lanHostIP != "" {
		lanBaseURL = formatHTTPJoinURL(lanHostIP, port)
	} else {
		ips, err := s.addrProvider()
		if err == nil {
			for _, ip := range ips {
				if isUsableLANIPv4(ip) {
					lanHostIP = ip.String()
					lanBaseURL = formatHTTPJoinURL(lanHostIP, port)
					break
				}
			}
		}
		if lanBaseURL == "" {
			needsHostConfirm = true
		}
	}

	if s.cfg.NetworkMode == config.NetworkModeHybrid {
		pubBase := strings.TrimRight(s.cfg.PublicBaseURL, "/")
		wanEnabled := pubBase != ""
		joinBase := lanBaseURL
		if pubBase != "" {
			joinBase = pubBase
		}
		return NetworkInfo{
			NetworkMode:             config.NetworkModeHybrid,
			JoinBaseURL:             joinBase,
			NeedsHostIPConfirmation: needsHostConfirm,
			HostIP:                  lanHostIP,
			Port:                    port,
			WANEnabled:              wanEnabled,
			ClientIsPrivateLAN:      isPrivateLAN,
			LANBaseURL:              lanBaseURL,
			PublicBaseURL:           pubBase,
		}
	}

	return NetworkInfo{
		NetworkMode:             config.NetworkModeLAN,
		JoinBaseURL:             lanBaseURL,
		NeedsHostIPConfirmation: needsHostConfirm,
		HostIP:                  lanHostIP,
		Port:                    port,
		WANEnabled:              false,
		ClientIsPrivateLAN:      isPrivateLAN,
		LANBaseURL:              lanBaseURL,
	}
}

// ListCategories returns all active quiz categories ordered for display.
func (s *Service) ListCategories(ctx context.Context) ([]CategoryDTO, error) {
	rows, err := s.q.ListActiveCategories(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	out := make([]CategoryDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, CategoryDTO{
			ID:          r.ID,
			Slug:        r.Slug,
			Name:        r.Name,
			Description: r.Description,
			OrderIndex:  r.OrderIndex,
		})
	}
	return out, nil
}

// Health verifies PostgreSQL and Redis connectivity.
func (s *Service) Health(ctx context.Context) (HealthStatus, bool) {
	status := HealthStatus{
		Status:   "ok",
		Postgres: "ok",
		Redis:    "ok",
	}
	healthy := true

	if s.db == nil {
		status.Postgres = "unconfigured"
		healthy = false
	} else if err := s.db.Ping(ctx); err != nil {
		status.Postgres = "error"
		healthy = false
	}

	if s.rdb == nil {
		status.Redis = "unconfigured"
		healthy = false
	} else if err := s.rdb.Ping(ctx).Err(); err != nil {
		status.Redis = "error"
		healthy = false
	}

	if !healthy {
		status.Status = "degraded"
	}
	return status, healthy
}

func formatHTTPJoinURL(host string, port int) string {
	if port == 80 || port == 0 {
		return fmt.Sprintf("http://%s", host)
	}
	return fmt.Sprintf("http://%s:%d", host, port)
}

func isUsableLANIPv4(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	if v4.IsLoopback() || v4.IsLinkLocalUnicast() || v4.IsMulticast() || v4.IsUnspecified() {
		return false
	}
	// Exclude Docker default (172.17.0.0/16) and Compose custom bridge pools (172.18.0.0/16 - 172.31.0.0/16).
	if v4[0] == 172 && v4[1] >= 17 && v4[1] <= 31 {
		return false
	}
	return v4.IsPrivate()
}

func defaultNetAddrProvider() ([]net.IP, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	ips := make([]net.IP, 0, len(addrs))
	for _, addr := range addrs {
		var ip net.IP
		switch v := addr.(type) {
		case *net.IPNet:
			ip = v.IP
		case *net.IPAddr:
			ip = v.IP
		}
		if ip != nil {
			ips = append(ips, ip)
		}
	}
	return ips, nil
}
