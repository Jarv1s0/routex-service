//go:build windows

package sys

import (
	"net"
	"testing"
)

func TestParseFakeIPRanges(t *testing.T) {
	ranges, err := parseFakeIPRanges([]string{"198.18.0.0/15", " ", "fc00::/18"})
	if err != nil {
		t.Fatalf("parseFakeIPRanges failed: %v", err)
	}
	if len(ranges) != 2 {
		t.Fatalf("expected 2 ranges, got %d", len(ranges))
	}
	if !ipInRanges(net.ParseIP("198.18.0.1"), ranges) {
		t.Fatal("expected 198.18.0.1 to match")
	}
	if ipInRanges(net.ParseIP("192.168.1.1"), ranges) {
		t.Fatal("expected 192.168.1.1 not to match")
	}

	if _, err := parseFakeIPRanges([]string{"invalid-cidr"}); err == nil {
		t.Fatal("expected invalid CIDR to fail")
	}
	if _, err := parseFakeIPRanges([]string{" "}); err == nil {
		t.Fatal("expected empty ranges to fail")
	}
}

func TestIsKnownTunAdapterAndNormalizeID(t *testing.T) {
	if !isKnownTunAdapter(tunAdapterInfo{name: "Meta", description: "Wintun Userspace Tunnel"}) {
		t.Fatal("expected Wintun description to match")
	}
	if isKnownTunAdapter(tunAdapterInfo{name: "Ethernet", description: "Intel(R) Ethernet Connection"}) {
		t.Fatal("expected normal ethernet adapter not to match")
	}
	if got := normalizeNetCfgInstanceID(" {ABC-123} "); got != "abc-123" {
		t.Fatalf("unexpected normalized id: %q", got)
	}
}
