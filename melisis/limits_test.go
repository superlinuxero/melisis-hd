// limits_test.go verifies normalized IP quotas, concurrency and slot cleanup.
package main

import (
	"fmt"
	"net"
	"sync"
	"testing"
)

func TestNormalizeSourceIPIPv4AndIPv6(t *testing.T) {
	if got := normalizeSourceIP(&net.TCPAddr{IP: net.IP{1, 2, 3}}); got != "" {
		t.Fatalf("invalid IP was normalized as %q", got)
	}
	ipv4 := normalizeSourceIP(&net.TCPAddr{IP: net.ParseIP("192.0.2.10")})
	if ipv4 != "192.0.2.10" {
		t.Fatalf("unexpected IPv4 normalization: %q", ipv4)
	}
	ipv6 := normalizeSourceIP(&net.TCPAddr{IP: net.ParseIP("2001:db8::10")})
	if ipv6 != "2001:db8::10" {
		t.Fatalf("unexpected IPv6 normalization: %q", ipv6)
	}
	mapped := normalizeSourceIP(&net.TCPAddr{IP: net.ParseIP("::ffff:192.0.2.10")})
	if mapped != "192.0.2.10" {
		t.Fatalf("mapped IPv4 was not normalized: %q", mapped)
	}
}

func TestConnectionLimiterPerIPGlobalAndRelease(t *testing.T) {
	limiter := NewConnectionLimiter()
	address := &net.TCPAddr{IP: net.ParseIP("192.0.2.20")}
	for i := 0; i < maxConnectionsPerIP; i++ {
		if _, ok := limiter.Admit(address); !ok {
			t.Fatalf("admission %d unexpectedly rejected", i)
		}
	}
	if _, ok := limiter.Admit(address); ok {
		t.Fatal("per-IP limit was not enforced")
	}
	limiter.Release("192.0.2.20")
	if _, ok := limiter.Admit(address); !ok {
		t.Fatal("released per-IP slot was not reusable")
	}
	limiter.Release("198.51.100.40")
	limiter.Release("198.51.100.40")
	limiter.mu.Lock()
	if limiter.total != maxConnectionsPerIP {
		t.Fatalf("unknown releases changed total: %d", limiter.total)
	}
	limiter.mu.Unlock()
}

func TestConnectionLimiterConcurrentAdmissionAndCleanup(t *testing.T) {
	limiter := NewConnectionLimiter()
	var group sync.WaitGroup
	admitted := make(chan string, maxGlobalConnections)
	for i := 0; i < maxGlobalConnections*2; i++ {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			ip := net.ParseIP(fmt.Sprintf("192.0.2.%d", index%250+1))
			if key, ok := limiter.Admit(&net.TCPAddr{IP: ip}); ok {
				admitted <- key
			}
		}(i)
	}
	group.Wait()
	close(admitted)
	count := 0
	for ip := range admitted {
		count++
		limiter.Release(ip)
	}
	if count > maxGlobalConnections {
		t.Fatalf("global limit exceeded: %d", count)
	}
	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	if limiter.total != 0 || len(limiter.perIP) != 0 {
		t.Fatalf("connection tracking was not cleaned: total=%d ips=%d", limiter.total, len(limiter.perIP))
	}
}
