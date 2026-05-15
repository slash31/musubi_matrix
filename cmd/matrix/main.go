package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"musubi-matrix/api"
	"musubi-matrix/internal/config"
	"musubi-matrix/internal/hdd"
	"musubi-matrix/internal/irremote"
	"musubi-matrix/internal/songdb"
)

//go:embed web
var webFS embed.FS

var version = "dev"

func main() {
	adbFlag := flag.String("adb", "", "ADB target (IP or hostname)")
	driveFlag := flag.String("drive", "", "Local drive path")
	portFlag := flag.Int("port", 8080, "HTTP server port")
	irFlag := flag.String("ir", "", "LIRC device for IR remote feature (e.g. /dev/lirc0). Empty = disabled.")
	irKeymapFlag := flag.String("ir-keymap", "", "Path to IR keymap JSON. Empty = use embedded keymap.")
	flag.Parse()

	// Auto-detect from positional arg if no flags given
	if *adbFlag == "" && *driveFlag == "" {
		if flag.NArg() == 1 {
			arg := flag.Arg(0)
			if looksLikePath(arg) {
				*driveFlag = arg
			} else {
				*adbFlag = arg
			}
		}
	}

	// Create HDD backend
	var h hdd.HDD
	var err error
	if *adbFlag != "" {
		h, err = hdd.NewADB(*adbFlag)
		if err != nil {
			log.Fatalf("ADB connect: %v", err)
		}
	} else if *driveFlag != "" {
		h, err = hdd.NewLocal(*driveFlag)
		if err != nil {
			log.Fatalf("Local drive: %v", err)
		}
	} else {
		// No target given — try the last known device, then scan the network.
		cfg := config.Load(config.DefaultPath())
		host := cfg.LastHost
		if host != "" {
			log.Printf("Connecting to last known device at %s...", host)
			h, err = hdd.NewADB(host)
			if err != nil {
				log.Printf("Last known device unavailable (%v), scanning network...", err)
				host = ""
				h = nil
			}
		}
		if h == nil {
			log.Printf("Scanning network for a Musubi device (20s timeout)...")
			discCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			host, err = hdd.Discover(discCtx)
			cancel()
			if err != nil {
				log.Fatalf("Discovery error: %v", err)
			}
			if host == "" {
				fmt.Fprintln(os.Stderr, "No Musubi device found on the network.")
				fmt.Fprintln(os.Stderr, "Use -adb <ip> to specify a device explicitly.")
				os.Exit(1)
			}
			h, err = hdd.NewADB(host)
			if err != nil {
				log.Fatalf("Connect to %s: %v", host, err)
			}
		}
		if host != cfg.LastHost {
			cfg.LastHost = host
			if saveErr := config.Save(config.DefaultPath(), cfg); saveErr != nil {
				log.Printf("Warning: failed to save config: %v", saveErr)
			}
		}
	}

	// Open SongDB
	db, err := songdb.Open(h)
	if err != nil {
		log.Fatalf("Open SongDB: %v", err)
	}

	// Create API server
	srv := api.NewServer(db, h)

	// Optional IR remote
	if *irFlag != "" {
		km, err := irremote.LoadKeymap(*irKeymapFlag)
		if err != nil {
			log.Fatalf("IR keymap: %v", err)
		}
		remote, err := irremote.Open(*irFlag, km)
		if err != nil {
			log.Fatalf("IR open %s: %v", *irFlag, err)
		}
		defer remote.Close()
		srv.Remote = remote
		fmt.Printf("IR remote enabled on %s (%d keys)\n", *irFlag, len(km.Keys))
	}

	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// Serve embedded web files at /
	webRoot, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("Embed web: %v", err)
	}
	mux.Handle("/", http.FileServer(http.FS(webRoot)))

	addr := fmt.Sprintf(":%d", *portFlag)
	httpServer := &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	// Shutdown handling
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		fmt.Println("\nShutting down...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		httpServer.Shutdown(shutdownCtx)
	}()

	// Print banner
	songCount, _ := db.Count()
	userCount, _ := db.UserCount()
	fmt.Println("┌─────────────────────────────────────┐")
	fmt.Println("│         MUSUBI MATRIX               │")
	fmt.Printf("│         v%-27s│\n", version)
	fmt.Println("├─────────────────────────────────────┤")
	fmt.Printf("│  Mode:   %-27s│\n", h.Mode())
	fmt.Printf("│  Target: %-27s│\n", truncate(h.Target(), 27))
	fmt.Printf("│  Songs:  %-27d│\n", songCount)
	fmt.Printf("│  Users:  %-27d│\n", userCount)
	fmt.Printf("│  Port:   %-27d│\n", *portFlag)
	fmt.Println("└─────────────────────────────────────┘")
	fmt.Printf("Listening on http://localhost:%d\n", *portFlag)

	if err := httpServer.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatalf("HTTP server: %v", err)
	}

	// Close SongDB (re-encrypts and pushes if dirty)
	fmt.Println("Saving databases...")
	if err := db.Close(); err != nil {
		log.Printf("Close SongDB: %v", err)
	}
	fmt.Println("Done.")
}

// looksLikePath returns true if the string looks like a filesystem path rather than a hostname/IP.
func looksLikePath(s string) bool {
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../") {
		return true
	}
	if strings.Contains(s, string(os.PathSeparator)) {
		return true
	}
	// If it parses as an IP, it's not a path
	if net.ParseIP(s) != nil {
		return false
	}
	// If it contains a dot and no slashes, treat as hostname
	if strings.Contains(s, ".") && !strings.Contains(s, "/") {
		return false
	}
	// Default: treat as path
	return true
}

// truncate shortens a string to maxLen, adding "..." if truncated.
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}
