package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

// Common TCP ports used as an ICMP substitute when raw/unprivileged ping fails.
// Order: SMB/RDP first (Windows LAN), then web/ssh, then printers/VNC.
var hostLivenessTCPPorts = []int{445, 139, 135, 3389, 443, 80, 8080, 8443, 22, 5900, 9100, 631}

// Ports scanned after a host is confirmed up — used to infer device_type.
var deviceFingerprintTCPPorts = []int{9100, 515, 631, 445, 139, 135, 3389, 22, 23, 80, 443, 161}

// probeHostAlive reports whether a host answers on the LAN.
// Prefer ICMP echo; fall back to TCP dials. Connection refused/reset counts as UP
// (host is live, port closed) — previously only "open" ports counted, so silent
// Windows/Linux boxes never appeared in CIDR discovery.
func probeHostAlive(ctx context.Context, host string) (ok bool, latencyMs float64, message string, port int) {
	if host == "" {
		return false, 0, "empty host", 0
	}
	if ok, lat, msg := icmpEcho(ctx, host); ok {
		return true, lat, msg, 0
	}
	var lastMsg string
	var lastLat float64
	for _, p := range hostLivenessTCPPorts {
		if ctx.Err() != nil {
			return false, lastLat, "cancelled", 0
		}
		alive, open, lat, msg := tcpLiveness(ctx, host, p)
		lastMsg, lastLat = msg, lat
		if alive {
			if open {
				return true, lat, fmt.Sprintf("tcp/%d open", p), p
			}
			return true, lat, fmt.Sprintf("tcp/%d refused (host up)", p), p
		}
	}
	return false, lastLat, "no ICMP/TCP reply: " + lastMsg, 0
}

func tcpLiveness(ctx context.Context, host string, port int) (alive, open bool, latencyMs float64, message string) {
	if port < 1 || port > 65535 {
		return false, false, 0, "bad port"
	}
	d := net.Dialer{Timeout: 600 * time.Millisecond}
	start := time.Now()
	c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	lat := float64(time.Since(start).Milliseconds())
	if err != nil {
		if isReachableTCPError(err) {
			return true, false, lat, err.Error()
		}
		return false, false, lat, err.Error()
	}
	_ = c.Close()
	return true, true, lat, "open"
}

// isReachableTCPError is true when the transport proves the host exists
// (RST / connection refused) rather than silence / unreachable.
func isReachableTCPError(err error) bool {
	if err == nil {
		return false
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Err != nil {
		err = op.Err
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		if errno == syscall.ECONNREFUSED {
			return true
		}
	}
	var sys *os.SyscallError
	if errors.As(err, &sys) {
		if errors.As(sys.Err, &errno) && errno == syscall.ECONNREFUSED {
			return true
		}
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "actively refused") ||
		strings.Contains(msg, "reset by peer") ||
		strings.Contains(msg, "forcibly closed")
}

// fingerprintOpenTCPPorts returns TCP ports that accepted a connection (open only).
func fingerprintOpenTCPPorts(ctx context.Context, host string) []int {
	if host == "" {
		return nil
	}
	var open []int
	for _, p := range deviceFingerprintTCPPorts {
		if ctx.Err() != nil {
			break
		}
		alive, isOpen, _, _ := tcpLiveness(ctx, host, p)
		if alive && isOpen {
			open = append(open, p)
		}
	}
	return open
}

// reverseHostname does a short reverse DNS lookup; returns "" on failure.
func reverseHostname(ctx context.Context, host string) string {
	if host == "" {
		return ""
	}
	r := &net.Resolver{}
	cctx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
	defer cancel()
	names, err := r.LookupAddr(cctx, host)
	if err != nil || len(names) == 0 {
		return ""
	}
	hn := strings.TrimSpace(strings.TrimSuffix(names[0], "."))
	if hn == "" || strings.EqualFold(hn, host) || net.ParseIP(hn) != nil {
		return ""
	}
	return hn
}

// icmpEcho sends one ICMP echo request. Tries unprivileged udp4 first, then raw ip4:icmp.
func icmpEcho(ctx context.Context, host string) (bool, float64, string) {
	ip := net.ParseIP(host)
	if ip == nil || ip.To4() == nil {
		return false, 0, "not ipv4"
	}
	deadline := time.Now().Add(800 * time.Millisecond)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}

	for _, network := range []string{"udp4", "ip4:icmp"} {
		c, err := icmp.ListenPacket(network, "0.0.0.0")
		if err != nil {
			continue
		}
		_ = c.SetDeadline(deadline)
		start := time.Now()
		msg := icmp.Message{
			Type: ipv4.ICMPTypeEcho,
			Code: 0,
			Body: &icmp.Echo{ID: os.Getpid() & 0xffff, Seq: 1, Data: []byte("arnet")},
		}
		b, err := msg.Marshal(nil)
		if err != nil {
			_ = c.Close()
			continue
		}
		var dst net.Addr
		if network == "udp4" {
			dst = &net.UDPAddr{IP: ip.To4()}
		} else {
			dst = &net.IPAddr{IP: ip.To4()}
		}
		if _, err := c.WriteTo(b, dst); err != nil {
			_ = c.Close()
			continue
		}
		reply := make([]byte, 1500)
		n, _, err := c.ReadFrom(reply)
		lat := float64(time.Since(start).Milliseconds())
		_ = c.Close()
		if err != nil {
			continue
		}
		rm, err := icmp.ParseMessage(1, reply[:n])
		if err != nil {
			continue
		}
		if rm.Type == ipv4.ICMPTypeEchoReply {
			return true, lat, "icmp echo"
		}
	}
	return false, 0, "icmp unavailable"
}
