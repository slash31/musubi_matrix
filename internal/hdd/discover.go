package hdd

import (
	"context"
	"encoding/binary"
	"log"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	adbTCPPort          = 5555
	discoverDialTimeout = 600 * time.Millisecond
	discoverWorkers     = 128
	maxScanHosts        = 2048
	minScanPrefix       = 20
)

// Discover scans local IPv4 subnets for a Musubi karaoke device with ADB
// listening on port 5555. Returns the IP of the first valid device found,
// or "" if none responded before ctx is cancelled.
func Discover(ctx context.Context) (string, error) {
	targets, err := discoverScanTargets()
	if err != nil {
		return "", err
	}
	if len(targets) == 0 {
		log.Printf("discover: no scannable IPv4 network found")
		return "", nil
	}
	log.Printf("discover: scanning %d address(es) on ADB port %d...", len(targets), adbTCPPort)

	candidates := tcpScan(ctx, targets)
	if len(candidates) == 0 {
		return "", nil
	}
	log.Printf("discover: %d candidate(s) with port %d open, verifying...", len(candidates), adbTCPPort)

	for _, ip := range candidates {
		if ctx.Err() != nil {
			break
		}
		if isMusubiADB(ip) {
			log.Printf("discover: found Musubi device at %s", ip)
			return ip, nil
		}
	}
	return "", nil
}

// isMusubiADB returns true if ip responds to ADB and has the KARAOKE directory
// structure that identifies a Musubi karaoke player.
func isMusubiADB(ip string) bool {
	target := ip + ":5555"
	cmd := exec.Command("adb", "connect", target)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return false
	}
	s := string(out)
	if !strings.Contains(s, "connected") && !strings.Contains(s, "already connected") {
		return false
	}
	_, err = detectKaraokeRoot(target)
	return err == nil
}

// tcpScan returns all addresses in targets that have adbTCPPort open.
func tcpScan(ctx context.Context, targets []string) []string {
	jobs := make(chan string)
	results := make(chan string)
	var wg sync.WaitGroup

	for i := 0; i < discoverWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ip := range jobs {
				if ctx.Err() != nil {
					return
				}
				addr := net.JoinHostPort(ip, strconv.Itoa(adbTCPPort))
				conn, err := net.DialTimeout("tcp", addr, discoverDialTimeout)
				if err == nil {
					conn.Close()
					select {
					case results <- ip:
					case <-ctx.Done():
						return
					}
				}
			}
		}()
	}

	go func() {
		defer close(jobs)
		for _, ip := range targets {
			select {
			case jobs <- ip:
			case <-ctx.Done():
				return
			}
		}
	}()

	go func() {
		wg.Wait()
		close(results)
	}()

	var found []string
	for ip := range results {
		found = append(found, ip)
	}
	return found
}

// discoverScanTargets enumerates every host address on attached IPv4 networks,
// excluding our own addresses, loopback, and subnets too wide to scan.
func discoverScanTargets() ([]string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var targets []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipnet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			self := ipnet.IP.To4()
			if self == nil {
				continue
			}
			ones, bits := ipnet.Mask.Size()
			if bits != 32 || ones < minScanPrefix {
				continue
			}
			hosts := discoverHostsIn(ipnet)
			if len(hosts) > maxScanHosts {
				log.Printf("discover: skipping %s — %d hosts exceeds scan cap", ipnet, len(hosts))
				continue
			}
			selfStr := self.String()
			for _, h := range hosts {
				if h == selfStr || seen[h] {
					continue
				}
				seen[h] = true
				targets = append(targets, h)
			}
		}
	}
	return targets, nil
}

// discoverHostsIn returns every usable host address in the given IPv4 network.
func discoverHostsIn(ipnet *net.IPNet) []string {
	base := ipnet.IP.Mask(ipnet.Mask).To4()
	if base == nil {
		return nil
	}
	ones, bits := ipnet.Mask.Size()
	if bits != 32 {
		return nil
	}
	start := binary.BigEndian.Uint32(base)
	count := uint32(1) << uint(32-ones)
	first, last := uint32(0), count
	if ones <= 30 {
		first, last = 1, count-1
	}
	hosts := make([]string, 0, last-first)
	for i := first; i < last; i++ {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], start+i)
		hosts = append(hosts, net.IP(b[:]).String())
	}
	return hosts
}
