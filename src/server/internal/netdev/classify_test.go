package netdev

import "testing"

func TestInferTypePrinterByPort(t *testing.T) {
	if got := InferType("", "", []int{9100}); got != "printer" {
		t.Fatalf("9100 => %q, want printer", got)
	}
}

func TestInferTypeHostBySMB(t *testing.T) {
	if got := InferType("", "", []int{445}); got != "host" {
		t.Fatalf("445 => %q, want host", got)
	}
}

func TestInferTypeSwitchBySysDescr(t *testing.T) {
	if got := InferType("", "Cisco IOS Software, Catalyst 2960", nil); got != "switch" {
		t.Fatalf("catalyst => %q, want switch", got)
	}
}

func TestInferTypeServerByHostname(t *testing.T) {
	if got := InferType("SRV-DC01", "", []int{445}); got != "server" {
		t.Fatalf("srv+smb => %q, want server", got)
	}
}

func TestInferTypeGatewayIP(t *testing.T) {
	if got := InferTypeIP("192.168.2.1", "", "", nil); got != "router" {
		t.Fatalf(".1 => %q, want router", got)
	}
}

func TestShouldReplaceType(t *testing.T) {
	if !ShouldReplaceType("unknown", "printer") {
		t.Fatal("should replace unknown")
	}
	if ShouldReplaceType("switch", "host") {
		t.Fatal("must not overwrite switch")
	}
}
