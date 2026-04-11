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
	"musubi-matrix/internal/hdd"
	"musubi-matrix/internal/songdb"
)

//go:embed web
var webFS embed.FS

var version = "dev"

func main() {
	adbFlag := flag.String("adb", "", "ADB target (IP or hostname)")
	driveFlag := flag.String("drive", "", "Local drive path")
	portFlag := flag.Int("port", 8080, "HTTP server port")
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

	if *adbFlag == "" && *driveFlag == "" {
		fmt.Fprintf(os.Stderr, "Musubi Matrix v%s\n\n", version)
		fmt.Fprintln(os.Stderr, "Usage:")
		fmt.Fprintln(os.Stderr, "  musubi-matrix -adb <ip>        Connect via ADB")
		fmt.Fprintln(os.Stderr, "  musubi-matrix -drive <path>    Use local drive")
		fmt.Fprintln(os.Stderr, "  musubi-matrix <ip-or-path>     Auto-detect mode")
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "Options:")
		flag.PrintDefaults()
		os.Exit(1)
	}

	// Create HDD backend
	var h hdd.HDD
	var err error
	if *adbFlag != "" {
		h, err = hdd.NewADB(*adbFlag)
		if err != nil {
			log.Fatalf("ADB connect: %v", err)
		}
	} else {
		h, err = hdd.NewLocal(*driveFlag)
		if err != nil {
			log.Fatalf("Local drive: %v", err)
		}
	}

	// Open SongDB
	db, err := songdb.Open(h)
	if err != nil {
		log.Fatalf("Open SongDB: %v", err)
	}

	// Create API server
	srv := api.NewServer(db, h)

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
