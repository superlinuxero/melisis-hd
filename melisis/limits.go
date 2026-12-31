// limits.go defines admission, timeout and per-session resource limits.
// It centralizes the production constants and protects counters with a mutex.
package main

import (
	"net"
	"sync"
	"time"
)

const (
	// These limits bound resource consumption before kernel and systemd controls.
	maxGlobalConnections = 100
	maxConnectionsPerIP  = 5
	handshakeTimeout     = 15 * time.Second
	sessionInactivity    = 60 * time.Second
	maxSessionDuration   = 5 * time.Minute
	maxAuthAttempts      = 3
	maxSessionChannels   = 1
	maxCommandBuffer     = 4096
)

// LifecycleTimeouts bounds SSH negotiation, idle sessions and absolute lifetime.
type LifecycleTimeouts struct {
	Handshake  time.Duration
	Inactivity time.Duration
	Maximum    time.Duration
}

func productionTimeouts() LifecycleTimeouts {
	// Keep production values separate from shortened integration-test timeouts.
	return LifecycleTimeouts{Handshake: handshakeTimeout, Inactivity: sessionInactivity, Maximum: maxSessionDuration}
}

// ConnectionLimiter tracks admitted connections; its mutex protects counters.
type ConnectionLimiter struct {
	mu        sync.Mutex
	total     int
	perIP     map[string]int
	maxGlobal int
	maxPerIP  int
}

func NewConnectionLimiter() *ConnectionLimiter {
	// A fresh limiter starts with no admitted connections.
	return &ConnectionLimiter{perIP: make(map[string]int), maxGlobal: maxGlobalConnections, maxPerIP: maxConnectionsPerIP}
}

func normalizeSourceIP(address net.Addr) string {
	// Normalize IPv4-mapped and native IPv6 addresses so one source has one quota.
	tcpAddress, ok := address.(*net.TCPAddr)
	if !ok || tcpAddress.IP == nil {
		return ""
	}
	if ipv4 := tcpAddress.IP.To4(); ipv4 != nil {
		return ipv4.String()
	}
	ipv6 := tcpAddress.IP.To16()
	if ipv6 == nil {
		return ""
	}
	return ipv6.String()
}

func (limiter *ConnectionLimiter) Admit(address net.Addr) (string, bool) {
	// Reject malformed addresses and quota excess without generating ban events.
	ip := normalizeSourceIP(address)
	if ip == "" {
		return "", false
	}
	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	if limiter.total >= limiter.maxGlobal || limiter.perIP[ip] >= limiter.maxPerIP {
		return ip, false
	}
	limiter.total++
	limiter.perIP[ip]++
	return ip, true
}

func (limiter *ConnectionLimiter) Release(ip string) {
	// Release exactly one admitted slot and remove empty per-IP counters.
	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	count, active := limiter.perIP[ip]
	if !active {
		return
	}
	limiter.total--
	if count <= 1 {
		delete(limiter.perIP, ip)
	} else {
		limiter.perIP[ip] = count - 1
	}
}
