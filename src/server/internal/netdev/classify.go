// Package netdev holds shared network-device helpers (type inference, etc.).
package netdev

import (
	"strings"
)

// InferType guesses device_type from hostname, SNMP sysDescr, and known open TCP ports.
// Returns one of: router, switch, printer, server, host, nas, firewall, ap, camera, unknown.
func InferType(hostname, sysdescr string, openPorts []int) string {
	return InferTypeIP("", hostname, sysdescr, openPorts)
}

// InferTypeIP is InferType with an optional IPv4 hint (e.g. *.1 → likely gateway/router).
func InferTypeIP(ip, hostname, sysdescr string, openPorts []int) string {
	blob := strings.ToLower(strings.Join([]string{hostname, sysdescr}, " "))
	portSet := map[int]bool{}
	for _, p := range openPorts {
		if p > 0 {
			portSet[p] = true
		}
	}

	switch {
	case containsAny(blob, "firewall", "forti", "pfsense", "opnsense", "palo alto", "sophos", "checkpoint"):
		return "firewall"
	case containsAny(blob, "router", "gateway") && !containsAny(blob, "windows"):
		return "router"
	case containsAny(blob, "nas", "synology", "qnap", "truenas", "true nas", "netapp"):
		return "nas"
	case containsAny(blob, "switch", "catalyst", "procurve", "nx-os", "aruba", "mikrotik", "edge switch"):
		return "switch"
	case containsAny(blob, "printer", "mfp", "laserjet", "officejet", "jetdirect",
		"kyocera", "xerox", "ricoh", "brother", "lexmark", "canon", "epson", "print server"):
		return "printer"
	case containsAny(blob, "access point", "aironet", "unifi", "wifi ap", "wireless ap", "wap"):
		return "ap"
	case containsAny(blob, "ip camera", "hikvision", "dahua", "onvif", "axis cam"):
		return "camera"
	case containsAny(blob, "server", "domain controller", "dc01", "srv"):
		return "server"
	}

	// Port fingerprints (no SNMP required).
	if portSet[9100] || portSet[515] || (portSet[631] && !portSet[445] && !portSet[3389]) {
		return "printer"
	}
	if portSet[3389] || portSet[445] || portSet[139] || portSet[135] {
		if containsAny(blob, "srv", "server", "dc", "sql", "exchange", "hyperv", "esxi") {
			return "server"
		}
		return "host"
	}
	if portSet[22] && !portSet[445] && !portSet[3389] {
		// SSH-only gear is often network/Linux; prefer switch only with naming cues.
		if containsAny(blob, "sw", "switch", "core", "dist") {
			return "switch"
		}
		if containsAny(blob, "srv", "server", "linux") {
			return "server"
		}
		return "host"
	}
	if portSet[23] && !portSet[445] { // classic managed switch telnet
		return "switch"
	}
	// Common LAN gateway address without other signals → router.
	if looksLikeGatewayIP(ip) && !portSet[445] && !portSet[3389] && !portSet[9100] {
		return "router"
	}
	if hostname != "" || sysdescr != "" || len(openPorts) > 0 {
		return "host"
	}
	return "unknown"
}

func looksLikeGatewayIP(ip string) bool {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return false
	}
	parts := strings.Split(ip, ".")
	if len(parts) != 4 {
		return false
	}
	return parts[3] == "1"
}

func containsAny(blob string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(blob, w) {
			return true
		}
	}
	return false
}

// ShouldReplaceType reports whether an existing type should be overwritten by a guess.
func ShouldReplaceType(existing, guessed string) bool {
	existing = strings.ToLower(strings.TrimSpace(existing))
	guessed = strings.ToLower(strings.TrimSpace(guessed))
	if guessed == "" || guessed == "unknown" {
		return false
	}
	if existing == "" || existing == "unknown" || existing == "host" {
		return guessed != existing
	}
	// Keep manually refined types (router/switch/printer/…).
	return false
}
