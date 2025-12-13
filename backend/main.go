package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/time/rate"
)

type DirInfo struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
}

type DirAnalysis struct {
	CurrentPath     string    `json:"currentPath"`
	TotalSize       int64     `json:"totalSize"`
	Items           []DirInfo `json:"items"`
	Truncated       bool      `json:"truncated"`
	TotalDiskSpace  uint64    `json:"totalDiskSpace"`
	FreeDiskSpace   uint64    `json:"freeDiskSpace"`
	UsedPercentage  float64   `json:"usedPercentage"`
}

const (
	maxDepth           = 20
	maxPathLength      = 4096
	maxItems           = 10000
	maxLimiters        = 10000
	baseDir            = "/data"
	rateLimitPerSecond = 5
	rateLimitBurst     = 10
	cleanupInterval    = 5 * time.Minute
	limiterTTL         = 10 * time.Minute
)

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type rateLimiterMap struct {
	visitors map[string]*visitor
	mu       sync.RWMutex
}

func newRateLimiterMap() *rateLimiterMap {
	rlm := &rateLimiterMap{
		visitors: make(map[string]*visitor),
	}
	go rlm.cleanupStaleEntries()
	return rlm
}

func (rlm *rateLimiterMap) getLimiter(ip string) *rate.Limiter {
	rlm.mu.Lock()
	defer rlm.mu.Unlock()

	v, exists := rlm.visitors[ip]
	if !exists {
		// Prevent unbounded map growth
		if len(rlm.visitors) >= maxLimiters {
			// Map is full, use a default restrictive limiter
			// This prevents memory exhaustion while maintaining some rate limiting
			return rate.NewLimiter(1, 2) // Very restrictive
		}

		limiter := rate.NewLimiter(rateLimitPerSecond, rateLimitBurst)
		rlm.visitors[ip] = &visitor{limiter, time.Now()}
		return limiter
	}

	v.lastSeen = time.Now()
	return v.limiter
}

func (rlm *rateLimiterMap) cleanupStaleEntries() {
	for {
		time.Sleep(cleanupInterval)
		rlm.mu.Lock()
		for ip, v := range rlm.visitors {
			if time.Since(v.lastSeen) > limiterTTL {
				delete(rlm.visitors, ip)
			}
		}
		rlm.mu.Unlock()
	}
}

var (
	limiters = newRateLimiterMap()
)

func setSecurityHeaders(w http.ResponseWriter) {
	// Restrict CORS to frontend origin
	allowedOrigin := os.Getenv("ALLOWED_ORIGIN")
	if allowedOrigin == "" {
		allowedOrigin = "http://localhost:3000"
	}
	w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

	// Security headers
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-XSS-Protection", "1; mode=block")
	w.Header().Set("Content-Security-Policy", "default-src 'self'")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
}

func isValidIP(ipStr string) bool {
	ip := net.ParseIP(ipStr)
	return ip != nil
}

func getIP(r *http.Request) string {
	var ip string

	// Check if we should trust proxy headers
	trustProxy := os.Getenv("TRUST_PROXY") == "true"

	if trustProxy {
		// When behind a trusted proxy, use X-Real-IP first
		realIP := r.Header.Get("X-Real-IP")
		if realIP != "" && isValidIP(strings.TrimSpace(realIP)) {
			return strings.TrimSpace(realIP)
		}

		// If no X-Real-IP, use the LAST IP from X-Forwarded-For
		// (the one added by our trusted proxy, not the client)
		forwarded := r.Header.Get("X-Forwarded-For")
		if forwarded != "" {
			ips := strings.Split(forwarded, ",")
			// Take the last IP (most recent proxy addition)
			if len(ips) > 0 {
				lastIP := strings.TrimSpace(ips[len(ips)-1])
				if isValidIP(lastIP) {
					return lastIP
				}
			}
		}
	}

	// Fall back to remote address (most secure, can't be spoofed)
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		// RemoteAddr might not have port
		ip = r.RemoteAddr
	}

	// Validate and return
	if isValidIP(strings.TrimSpace(ip)) {
		return strings.TrimSpace(ip)
	}

	// Last resort fallback
	return "unknown"
}

func rateLimitMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := getIP(r)
		limiter := limiters.getLimiter(ip)

		if !limiter.Allow() {
			setSecurityHeaders(w)
			log.Printf("Rate limit exceeded for IP: %q", ip)
			http.Error(w, "Rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next(w, r)
	}
}

func validatePath(path string) (string, error) {
	// Check path length
	if len(path) > maxPathLength {
		return "", fmt.Errorf("path too long")
	}

	// Clean the path to resolve .. and .
	cleanPath := filepath.Clean(path)

	// Ensure it's an absolute path
	if !filepath.IsAbs(cleanPath) {
		return "", fmt.Errorf("path must be absolute")
	}

	// Check if path is within baseDir
	if cleanPath != baseDir && !strings.HasPrefix(cleanPath, baseDir+"/") {
		return "", fmt.Errorf("path must be within %s", baseDir)
	}

	// Check if path exists and get real path (resolves symlinks)
	realPath, err := filepath.EvalSymlinks(cleanPath)
	if err != nil {
		// Path doesn't exist or can't be accessed
		return "", fmt.Errorf("invalid path")
	}

	// Verify the real path is still within baseDir
	if realPath != baseDir && !strings.HasPrefix(realPath, baseDir+"/") {
		return "", fmt.Errorf("symlink points outside allowed directory")
	}

	// CRITICAL FIX: Return realPath (resolved symlinks) not cleanPath
	// This prevents TOCTOU race conditions
	return realPath, nil
}

func addSizeWithOverflowCheck(current, toAdd int64) int64 {
	if toAdd > 0 && current > math.MaxInt64-toAdd {
		return math.MaxInt64
	}
	return current + toAdd
}

func getDiskStats(path string) (totalSpace uint64, freeSpace uint64, err error) {
	var stat syscall.Statfs_t
	err = syscall.Statfs(path, &stat)
	if err != nil {
		return 0, 0, err
	}

	// Total space = block size * total blocks
	// Free space = block size * free blocks available to non-root users
	totalSpace = uint64(stat.Bsize) * stat.Blocks
	freeSpace = uint64(stat.Bsize) * stat.Bavail

	return totalSpace, freeSpace, nil
}

func getDirSize(ctx context.Context, path string, currentDepth int) (int64, error) {
	if currentDepth > maxDepth {
		return 0, fmt.Errorf("max depth exceeded")
	}

	var size int64

	err := filepath.Walk(path, func(walkPath string, info fs.FileInfo, err error) error {
		// Check context cancellation
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		if err != nil {
			// Skip directories we can't access
			return nil
		}

		// CRITICAL FIX: Check for symlinks BEFORE following
		// Use Lstat to get info about the link itself, not its target
		linkInfo, err := os.Lstat(walkPath)
		if err != nil {
			return nil
		}

		// Skip all symlinks (both file and directory symlinks)
		if linkInfo.Mode()&os.ModeSymlink != 0 {
			// If the current path being walked is a directory symlink, skip it
			if info != nil && info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		// Check depth
		relPath, err := filepath.Rel(path, walkPath)
		if err != nil {
			return nil
		}
		depth := strings.Count(relPath, string(os.PathSeparator))
		if depth > maxDepth {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if !info.IsDir() {
			// Add with overflow protection
			size = addSizeWithOverflowCheck(size, info.Size())
		}
		return nil
	})
	return size, err
}

func analyzeDirectory(ctx context.Context, basePath string) (*DirAnalysis, error) {
	entries, err := os.ReadDir(basePath)
	if err != nil {
		return nil, err
	}

	var items []DirInfo
	var totalSize int64
	truncated := false

	for i, entry := range entries {
		// Check context cancellation
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		// Limit number of items to prevent unbounded memory consumption
		if i >= maxItems {
			truncated = true
			log.Printf("Directory %s has more than %d items, truncating", basePath, maxItems)
			break
		}

		fullPath := filepath.Join(basePath, entry.Name())

		// Use Lstat to check for symlinks without following them
		fileInfo, err := os.Lstat(fullPath)
		if err != nil {
			log.Printf("Error accessing %s: %v", fullPath, err)
			continue
		}

		// Skip symlinks to prevent following them outside baseDir
		if fileInfo.Mode()&os.ModeSymlink != 0 {
			continue
		}

		var size int64
		if entry.IsDir() {
			// FIXED: Handle errors from getDirSize
			dirSize, err := getDirSize(ctx, fullPath, 0)
			if err != nil {
				log.Printf("Error getting size for directory %s: %v", fullPath, err)
				// Use 0 size but still include the directory
				size = 0
			} else {
				size = dirSize
			}
		} else {
			size = fileInfo.Size()
		}

		items = append(items, DirInfo{
			Name:  entry.Name(),
			Size:  size,
			Path:  fullPath,
			IsDir: entry.IsDir(),
		})

		// Add with overflow protection
		totalSize = addSizeWithOverflowCheck(totalSize, size)
	}

	// Sort by size descending
	sort.Slice(items, func(i, j int) bool {
		return items[i].Size > items[j].Size
	})

	// Get disk space statistics
	totalDiskSpace, freeDiskSpace, err := getDiskStats(basePath)
	if err != nil {
		log.Printf("Error getting disk stats for %s: %v", basePath, err)
		// Continue without disk stats
		totalDiskSpace = 0
		freeDiskSpace = 0
	}

	// Calculate percentage of disk space used by current directory
	var usedPercentage float64
	if totalDiskSpace > 0 {
		usedPercentage = (float64(totalSize) / float64(totalDiskSpace)) * 100
	}

	return &DirAnalysis{
		CurrentPath:    basePath,
		TotalSize:      totalSize,
		Items:          items,
		Truncated:      truncated,
		TotalDiskSpace: totalDiskSpace,
		FreeDiskSpace:  freeDiskSpace,
		UsedPercentage: usedPercentage,
	}, nil
}

func analyzeHandler(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w)

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	// Only allow GET requests
	if r.Method != "GET" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get path from query parameter, default to /data
	path := r.URL.Query().Get("path")
	if path == "" {
		path = baseDir
	}

	// Validate and sanitize the path
	validPath, err := validatePath(path)
	if err != nil {
		// FIXED: Use %q to quote path and prevent log injection
		log.Printf("Invalid path request from %s: %q, error: %v", getIP(r), path, err)
		http.Error(w, "Invalid path", http.StatusForbidden)
		return
	}

	// Create context with timeout for request cancellation
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	// Analyze the directory
	analysis, err := analyzeDirectory(ctx, validPath)
	if err != nil {
		// FIXED: Use %q to quote path and prevent log injection
		log.Printf("Error analyzing directory %q from %s: %v", validPath, getIP(r), err)

		// Check if error was due to context cancellation
		if err == context.Canceled || err == context.DeadlineExceeded {
			http.Error(w, "Request timeout or cancelled", http.StatusRequestTimeout)
		} else {
			http.Error(w, "Error analyzing directory", http.StatusInternalServerError)
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(analysis); err != nil {
		log.Printf("Error encoding JSON response: %v", err)
	}
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w)
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

func main() {
	// Apply rate limiting middleware to analyze endpoint
	http.HandleFunc("/api/analyze", rateLimitMiddleware(analyzeHandler))
	http.HandleFunc("/api/health", healthHandler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Add timeouts for security
	server := &http.Server{
		Addr:           ":" + port,
		ReadTimeout:    10 * time.Second,
		WriteTimeout:   30 * time.Second,
		IdleTimeout:    60 * time.Second,
		MaxHeaderBytes: 1 << 20, // 1 MB
	}

	log.Printf("Server starting on port %s", port)
	log.Fatal(server.ListenAndServe())
}
