package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/time/rate"
)

type DirInfo struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
	// CachedAt (unix ms) is set when the size was reused from a recent scan.
	CachedAt int64 `json:"cachedAt,omitempty"`
}

type DirAnalysis struct {
	CurrentPath    string       `json:"currentPath"`
	TotalSize      int64        `json:"totalSize"`
	Items          []DirInfo    `json:"items"`
	Truncated      bool         `json:"truncated"`
	TotalDiskSpace uint64       `json:"totalDiskSpace"`
	FreeDiskSpace  uint64       `json:"freeDiskSpace"`
	UsedPercentage float64      `json:"usedPercentage"`
	MountPoints    []MountPoint `json:"mountPoints,omitempty"`
	HasMountPoints bool         `json:"hasMountPoints"`
}

// MountPoint is one distinct volume mounted below the analysed path. Several
// mounts of the same volume (e.g. NFS shares of one NAS volume) are merged into
// one entry listing all of them in Shares.
type MountPoint struct {
	Path           string   `json:"path"`
	Label          string   `json:"label"`
	FsType         string   `json:"fsType"`
	Network        bool     `json:"network"`
	Shares         []string `json:"shares"`
	TotalSpace     uint64   `json:"totalSpace"`
	FreeSpace      uint64   `json:"freeSpace"`
	UsedPercentage float64  `json:"usedPercentage"`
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

// analyzeTimeout bounds one analysis. Override with ANALYZE_TIMEOUT (Go duration, e.g. "20m")
// for very large network shares.
var analyzeTimeout = 10 * time.Minute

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

// getFilesystemID returns the filesystem ID for a given path
func getFilesystemID(path string) (uint64, error) {
	var stat syscall.Stat_t
	err := syscall.Stat(path, &stat)
	if err != nil {
		return 0, err
	}
	// Return device ID which is unique per filesystem/mount point
	return uint64(stat.Dev), nil
}

// ---- Volume detection -------------------------------------------------------
//
// Disk totals must count every filesystem mounted anywhere below the analysed
// path (not just immediate children), and must count a volume once even when
// it is mounted several times (e.g. three NFS shares of one NAS volume).

type mountEntry struct {
	mountPoint string
	devID      string // major:minor
	fsType     string
	source     string
}

func unescapeMountField(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+4 <= len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(v))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func readMountInfo() ([]mountEntry, error) {
	raw, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	var out []mountEntry
	for _, line := range strings.Split(string(raw), "\n") {
		left, right, ok := strings.Cut(line, " - ")
		if !ok {
			continue
		}
		lf, rf := strings.Fields(left), strings.Fields(right)
		if len(lf) < 5 || len(rf) < 2 {
			continue
		}
		out = append(out, mountEntry{
			mountPoint: unescapeMountField(lf[4]),
			devID:      lf[2],
			fsType:     rf[0],
			source:     unescapeMountField(rf[1]),
		})
	}
	return out, nil
}

func isNetworkFS(fsType string) bool {
	return strings.HasPrefix(fsType, "nfs") || fsType == "cifs" || strings.HasPrefix(fsType, "smb") ||
		strings.Contains(fsType, "sshfs") || fsType == "9p"
}

func networkHost(source string) string {
	if strings.HasPrefix(source, "//") { // cifs: //host/share
		rest := strings.TrimPrefix(source, "//")
		host, _, _ := strings.Cut(rest, "/")
		return host
	}
	host, _, _ := strings.Cut(source, ":") // nfs: host:/export
	return host
}

// volumeKey identifies the storage behind a mount. Network shares of one server
// volume report identical capacity, so host+capacity collapses them; local mounts
// are keyed by device number, which also collapses bind mounts of one partition.
func volumeKey(m mountEntry, total uint64) string {
	if isNetworkFS(m.fsType) {
		return fmt.Sprintf("net|%s|%d", networkHost(m.source), total)
	}
	return "dev|" + m.devID
}

func commonPathPrefix(a, b string) string {
	as, bs := strings.Split(a, "/"), strings.Split(b, "/")
	n := 0
	for n < len(as) && n < len(bs) && as[n] == bs[n] {
		n++
	}
	return strings.Join(as[:n], "/")
}

// collectVolumes returns aggregated capacity for basePath's own filesystem plus
// every distinct volume mounted below it.
func collectVolumes(basePath string) (total, free uint64, volumes []MountPoint) {
	baseTotal, baseFree, err := getDiskStats(basePath)
	if err != nil {
		log.Printf("Error getting disk stats for %s: %v", basePath, err)
	}
	total, free = baseTotal, baseFree

	mounts, err := readMountInfo()
	if err != nil {
		log.Printf("Cannot read mountinfo (%v); disk totals cover %s only", err, basePath)
		return total, free, nil
	}

	// The mount that contains basePath is the longest mount point prefixing it.
	var baseMount mountEntry
	for _, m := range mounts {
		if (basePath == m.mountPoint || strings.HasPrefix(basePath, strings.TrimSuffix(m.mountPoint, "/")+"/")) &&
			len(m.mountPoint) >= len(baseMount.mountPoint) {
			baseMount = m
		}
	}
	seen := map[string]int{volumeKey(baseMount, baseTotal): -1}

	for _, m := range mounts {
		if !strings.HasPrefix(m.mountPoint, basePath+"/") {
			continue
		}
		t, f, err := getDiskStats(m.mountPoint)
		if err != nil || t == 0 {
			continue
		}
		key := volumeKey(m, t)
		if idx, ok := seen[key]; ok {
			if idx >= 0 {
				v := &volumes[idx]
				v.Shares = append(v.Shares, m.mountPoint)
				if v.Network {
					v.Label = commonPathPrefix(v.Label, m.source)
				}
			}
			continue
		}
		seen[key] = len(volumes)
		used := 0.0
		if t > 0 {
			used = float64(t-f) / float64(t) * 100
		}
		volumes = append(volumes, MountPoint{
			Path:           m.mountPoint,
			Label:          m.source,
			FsType:         m.fsType,
			Network:        isNetworkFS(m.fsType),
			Shares:         []string{m.mountPoint},
			TotalSpace:     t,
			FreeSpace:      f,
			UsedPercentage: used,
		})
		total += t
		free += f
	}
	return total, free, volumes
}

// ---- Size cache ---------------------------------------------------------------
//
// Every directory size computed by a completed walk is remembered. Fresh entries
// (younger than cacheTTL) are reused, so drilling into a folder right after its
// parent was scanned is instant. Older entries still serve as an estimate that
// lets the UI show real percentage progress on a rescan.

type cacheEntry struct {
	size int64
	at   time.Time
}

type sizeCache struct {
	mu sync.RWMutex
	m  map[string]cacheEntry
}

const maxCacheEntries = 500000

var (
	cacheTTL = 30 * time.Minute
	dirCache = &sizeCache{m: make(map[string]cacheEntry)}
)

func (c *sizeCache) fresh(path string) (cacheEntry, bool) {
	if cacheTTL <= 0 {
		return cacheEntry{}, false
	}
	c.mu.RLock()
	e, ok := c.m[path]
	c.mu.RUnlock()
	return e, ok && time.Since(e.at) < cacheTTL
}

func (c *sizeCache) last(path string) (int64, bool) {
	c.mu.RLock()
	e, ok := c.m[path]
	c.mu.RUnlock()
	return e.size, ok
}

func (c *sizeCache) put(path string, size int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.m[path]; !exists && len(c.m) >= maxCacheEntries {
		for k, e := range c.m {
			if time.Since(e.at) > cacheTTL {
				delete(c.m, k)
			}
		}
		if len(c.m) >= maxCacheEntries {
			return
		}
	}
	c.m[path] = cacheEntry{size: size, at: time.Now()}
}

// ---- Parallel directory sizing ----------------------------------------------

var scanWorkers = 16

// childBucket accumulates the live size of one immediate child of the item being
// scanned, so the UI can show the breakdown filling in.
type childBucket struct {
	name  string
	isDir bool
	bytes atomic.Int64
	done  atomic.Bool
}

// scanProgress holds live counters for the item currently being sized.
type scanProgress struct {
	files      atomic.Int64
	bytes      atomic.Int64
	currentDir atomic.Value // string
	buckets    atomic.Pointer[[]*childBucket]
}

func (p *scanProgress) dir() string {
	if v, ok := p.currentDir.Load().(string); ok {
		return v
	}
	return ""
}

type sizer struct {
	ctx   context.Context
	sem   chan struct{} // tokens for extra goroutines; acquired only with try
	prog  *scanProgress
	fresh bool
}

func newSizer(ctx context.Context, prog *scanProgress, fresh bool) *sizer {
	if prog == nil {
		prog = &scanProgress{}
	}
	extra := scanWorkers - 1
	if extra < 0 {
		extra = 0
	}
	return &sizer{ctx: ctx, sem: make(chan struct{}, extra), prog: prog, fresh: fresh}
}

// spawn runs fn on a new goroutine when a worker token is free, otherwise inline.
// Never blocking on the semaphore makes nested use deadlock-free.
func (s *sizer) spawn(wg *sync.WaitGroup, fn func()) {
	select {
	case s.sem <- struct{}{}:
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-s.sem }()
			fn()
		}()
	default:
		fn()
	}
}

func (s *sizer) countFile(size int64, bucket *atomic.Int64) {
	s.prog.files.Add(1)
	s.prog.bytes.Add(size)
	bucket.Add(size)
}

// dirSize returns the total size of everything under path (symlinks are never
// followed). Sizes are streamed into bucket and s.prog as they are found.
func (s *sizer) dirSize(path string, depth int, bucket *atomic.Int64) int64 {
	if s.ctx.Err() != nil || depth > maxDepth {
		return 0
	}
	if !s.fresh {
		if e, ok := dirCache.fresh(path); ok {
			s.prog.bytes.Add(e.size)
			bucket.Add(e.size)
			return e.size
		}
	}
	s.prog.currentDir.Store(path)
	entries, err := os.ReadDir(path)
	if err != nil {
		return 0 // unreadable: skip, as before
	}

	var files int64
	var sub atomic.Int64
	var wg sync.WaitGroup
	for _, e := range entries {
		if s.ctx.Err() != nil {
			break
		}
		if e.Type()&fs.ModeSymlink != 0 {
			continue
		}
		child := filepath.Join(path, e.Name())
		if e.IsDir() {
			s.spawn(&wg, func() { sub.Add(s.dirSize(child, depth+1, bucket)) })
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = addSizeWithOverflowCheck(files, info.Size())
		s.countFile(info.Size(), bucket)
	}
	wg.Wait()

	total := addSizeWithOverflowCheck(files, sub.Load())
	if s.ctx.Err() == nil {
		dirCache.put(path, total)
	}
	return total
}

// sizeItem sizes one top-level item, tracking each immediate child separately.
// cachedAt is non-zero when the whole result came from the cache.
func (s *sizer) sizeItem(path string) (size int64, cachedAt time.Time) {
	if !s.fresh {
		if e, ok := dirCache.fresh(path); ok {
			return e.size, e.at
		}
	}
	s.prog.currentDir.Store(path)
	entries, err := os.ReadDir(path)
	if err != nil {
		return 0, time.Time{}
	}

	filesBucket := &childBucket{name: "(files directly in this folder)"}
	buckets := make([]*childBucket, 0, len(entries)+1)
	for _, e := range entries {
		if e.IsDir() && e.Type()&fs.ModeSymlink == 0 {
			buckets = append(buckets, &childBucket{name: e.Name(), isDir: true})
		}
	}
	buckets = append(buckets, filesBucket)
	s.prog.buckets.Store(&buckets)

	var files int64
	var sub atomic.Int64
	var wg sync.WaitGroup
	bi := 0
	for _, e := range entries {
		if s.ctx.Err() != nil {
			break
		}
		if e.Type()&fs.ModeSymlink != 0 {
			continue
		}
		child := filepath.Join(path, e.Name())
		if e.IsDir() {
			b := buckets[bi]
			bi++
			s.spawn(&wg, func() {
				sub.Add(s.dirSize(child, 1, &b.bytes))
				b.done.Store(true)
			})
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = addSizeWithOverflowCheck(files, info.Size())
		s.countFile(info.Size(), &filesBucket.bytes)
	}
	filesBucket.done.Store(true)
	wg.Wait()

	total := addSizeWithOverflowCheck(files, sub.Load())
	if s.ctx.Err() == nil {
		dirCache.put(path, total)
	}
	return total, time.Time{}
}

func analyzeDirectory(ctx context.Context, basePath string, fresh bool) (*DirAnalysis, error) {
	entries, err := os.ReadDir(basePath)
	if err != nil {
		return nil, err
	}
	truncated := len(entries) > maxItems
	if truncated {
		log.Printf("Directory %s has more than %d items, truncating", basePath, maxItems)
		entries = entries[:maxItems]
	}

	s := newSizer(ctx, nil, fresh)
	var items []DirInfo
	var totalSize int64
	for _, entry := range entries {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		fullPath := filepath.Join(basePath, entry.Name())
		fileInfo, err := os.Lstat(fullPath)
		if err != nil || fileInfo.Mode()&os.ModeSymlink != 0 {
			continue
		}
		item := DirInfo{Name: entry.Name(), Path: fullPath, IsDir: entry.IsDir()}
		if entry.IsDir() {
			size, at := s.sizeItem(fullPath)
			item.Size = size
			if !at.IsZero() {
				item.CachedAt = at.UnixMilli()
			}
		} else {
			item.Size = fileInfo.Size()
		}
		items = append(items, item)
		totalSize = addSizeWithOverflowCheck(totalSize, item.Size)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	sort.Slice(items, func(i, j int) bool { return items[i].Size > items[j].Size })
	total, free, volumes := collectVolumes(basePath)
	return buildAnalysis(basePath, items, totalSize, truncated, total, free, volumes), nil
}

func buildAnalysis(basePath string, items []DirInfo, totalSize int64, truncated bool, total, free uint64, volumes []MountPoint) *DirAnalysis {
	var used float64
	if total > 0 {
		used = float64(totalSize) / float64(total) * 100
	}
	if items == nil {
		items = []DirInfo{}
	}
	return &DirAnalysis{
		CurrentPath:    basePath,
		TotalSize:      totalSize,
		Items:          items,
		Truncated:      truncated,
		TotalDiskSpace: total,
		FreeDiskSpace:  free,
		UsedPercentage: used,
		MountPoints:    volumes,
		HasMountPoints: len(volumes) > 0,
	}
}

// StreamUpdate represents a progress update sent via SSE.
//
// Event types:
//
//	start    – sent once; lists every entry that will be sized (Entries) and disk totals
//	scanning – sent every scanTickInterval while a directory is being walked (Scan);
//	           doubles as a keep-alive so proxies never see an idle connection
//	progress – sent after items finish; carries the partial, sorted Analysis
//	complete – final Analysis
//	error    – Message; Partial=true when Analysis holds results gathered before a timeout
type StreamUpdate struct {
	Type     string       `json:"type"`
	Progress int          `json:"progress,omitempty"`
	Total    int          `json:"total,omitempty"`
	Item     *DirInfo     `json:"item,omitempty"`
	Analysis *DirAnalysis `json:"analysis,omitempty"`
	Message  string       `json:"message,omitempty"`
	Entries  []EntryStub  `json:"entries,omitempty"`
	Scan     *ScanStatus  `json:"scan,omitempty"`
	Partial  bool         `json:"partial,omitempty"`
	TimeoutS int          `json:"timeoutSeconds,omitempty"`
}

// EntryStub is an entry known to exist but not yet sized.
type EntryStub struct {
	Name  string `json:"name"`
	IsDir bool   `json:"isDir"`
}

// ChildStatus is the live size of one immediate child of the item being scanned.
type ChildStatus struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Done  bool   `json:"done"`
	IsDir bool   `json:"isDir"`
}

// ScanStatus describes the item currently being sized.
type ScanStatus struct {
	Name          string        `json:"name"`
	Index         int           `json:"index"` // 1-based position among Total
	FilesScanned  int64         `json:"filesScanned"`
	BytesScanned  int64         `json:"bytesScanned"`
	EstimateBytes int64         `json:"estimateBytes,omitempty"` // size at the last completed scan, if known
	CurrentDir    string        `json:"currentDir"`
	ElapsedMs     int64         `json:"elapsedMs"`
	OnMount       bool          `json:"onMount"` // currentDir is on a different filesystem (NFS share, USB disk, ...)
	Children      []ChildStatus `json:"children,omitempty"`
	ChildrenTotal int           `json:"childrenTotal,omitempty"`
	ChildrenDone  int           `json:"childrenDone,omitempty"`
}

const (
	scanTickInterval    = 500 * time.Millisecond
	progressMinInterval = 250 * time.Millisecond
	maxChildrenReported = 15
)

func childStatuses(p *scanProgress) (out []ChildStatus, total, done int) {
	bp := p.buckets.Load()
	if bp == nil {
		return nil, 0, 0
	}
	for _, b := range *bp {
		d := b.done.Load()
		if d {
			done++
		}
		sz := b.bytes.Load()
		if !b.isDir && sz == 0 {
			continue // hide an empty "(files ...)" bucket
		}
		out = append(out, ChildStatus{Name: b.name, Size: sz, Done: d, IsDir: b.isDir})
	}
	total = len(*bp)
	sort.Slice(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	if len(out) > maxChildrenReported {
		out = out[:maxChildrenReported]
	}
	return out, total, done
}

// analyzeDirectoryStreaming analyzes a directory and sends updates via send,
// which returns false once the client is gone.
func analyzeDirectoryStreaming(ctx context.Context, basePath string, fresh bool, send func(StreamUpdate) bool) error {
	entries, err := os.ReadDir(basePath)
	if err != nil {
		return err
	}

	truncated := len(entries) > maxItems
	if truncated {
		log.Printf("Directory %s has more than %d items, truncating", basePath, maxItems)
		entries = entries[:maxItems]
	}
	totalEntries := len(entries)

	baseDev, _ := getFilesystemID(basePath)
	diskTotal, diskFree, volumes := collectVolumes(basePath)

	stubs := make([]EntryStub, 0, totalEntries)
	for _, e := range entries {
		if e.Type()&fs.ModeSymlink != 0 {
			continue
		}
		stubs = append(stubs, EntryStub{Name: e.Name(), IsDir: e.IsDir()})
	}

	var items []DirInfo
	var totalSize int64
	snapshot := func() *DirAnalysis {
		sorted := make([]DirInfo, len(items))
		copy(sorted, items)
		sort.Slice(sorted, func(a, b int) bool { return sorted[a].Size > sorted[b].Size })
		return buildAnalysis(basePath, sorted, totalSize, truncated, diskTotal, diskFree, volumes)
	}

	if !send(StreamUpdate{
		Type:     "start",
		Total:    totalEntries,
		Entries:  stubs,
		TimeoutS: int(analyzeTimeout.Seconds()),
		Analysis: snapshot(),
	}) {
		return ctx.Err()
	}

	s := newSizer(ctx, nil, fresh)
	lastProgress := time.Time{}

	for i, entry := range entries {
		if ctx.Err() != nil {
			return &partialError{err: ctx.Err(), analysis: snapshot(), current: entry.Name()}
		}

		fullPath := filepath.Join(basePath, entry.Name())
		fileInfo, err := os.Lstat(fullPath)
		if err != nil {
			log.Printf("Error accessing %s: %v", fullPath, err)
			continue
		}
		if fileInfo.Mode()&os.ModeSymlink != 0 {
			continue
		}

		item := DirInfo{Name: entry.Name(), Path: fullPath, IsDir: entry.IsDir()}
		if entry.IsDir() {
			prog := &scanProgress{}
			prog.currentDir.Store(fullPath)
			s.prog = prog
			itemStart := time.Now()
			index := i + 1
			var estimate int64
			if v, ok := dirCache.last(fullPath); ok {
				estimate = v
			}

			// Emit live "scanning" events while this directory is walked.
			tickDone := make(chan struct{})
			tickExited := make(chan struct{})
			go func() {
				defer close(tickExited)
				ticker := time.NewTicker(scanTickInterval)
				defer ticker.Stop()
				lastDir, onMount := "", false
				for {
					select {
					case <-tickDone:
						return
					case <-ctx.Done():
						return
					case <-ticker.C:
						dir := prog.dir()
						if dir != lastDir {
							// At most one stat per tick: cheap even on NFS.
							if dev, err := getFilesystemID(dir); err == nil {
								onMount = dev != baseDev
							}
							lastDir = dir
						}
						rel, err := filepath.Rel(basePath, dir)
						if err != nil {
							rel = dir
						}
						children, cTotal, cDone := childStatuses(prog)
						send(StreamUpdate{
							Type:     "scanning",
							Progress: i,
							Total:    totalEntries,
							Scan: &ScanStatus{
								Name:          entry.Name(),
								Index:         index,
								FilesScanned:  prog.files.Load(),
								BytesScanned:  prog.bytes.Load(),
								EstimateBytes: estimate,
								CurrentDir:    rel,
								ElapsedMs:     time.Since(itemStart).Milliseconds(),
								OnMount:       onMount,
								Children:      children,
								ChildrenTotal: cTotal,
								ChildrenDone:  cDone,
							},
						})
					}
				}
			}()

			size, cachedAt := s.sizeItem(fullPath)
			close(tickDone)
			<-tickExited
			if ctx.Err() != nil {
				return &partialError{err: ctx.Err(), analysis: snapshot(), current: entry.Name()}
			}
			item.Size = size
			if !cachedAt.IsZero() {
				item.CachedAt = cachedAt.UnixMilli()
			}
			if d := time.Since(itemStart); d > 10*time.Second {
				log.Printf("Sized %s in %v (%d files)", fullPath, d.Round(time.Second), prog.files.Load())
			}
		} else {
			item.Size = fileInfo.Size()
		}

		items = append(items, item)
		totalSize = addSizeWithOverflowCheck(totalSize, item.Size)

		// Progress after every item, throttled so huge flat directories don't flood the client.
		if i == totalEntries-1 || time.Since(lastProgress) >= progressMinInterval {
			lastProgress = time.Now()
			if !send(StreamUpdate{
				Type:     "progress",
				Progress: i + 1,
				Total:    totalEntries,
				Item:     &item,
				Analysis: snapshot(),
				Message:  fmt.Sprintf("Analyzed %d/%d items...", i+1, totalEntries),
			}) {
				return ctx.Err()
			}
		}
	}

	send(StreamUpdate{
		Type:     "complete",
		Analysis: snapshot(),
		Message:  fmt.Sprintf("Analysis complete: %d items", len(items)),
	})
	return nil
}

// partialError carries whatever was computed before the context ended.
type partialError struct {
	err      error
	analysis *DirAnalysis
	current  string
}

func (e *partialError) Error() string { return e.err.Error() }
func (e *partialError) Unwrap() error { return e.err }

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
	analysis, err := analyzeDirectory(ctx, validPath, r.URL.Query().Get("fresh") == "1")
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

func analyzeStreamHandler(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w)

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != "GET" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming not supported", http.StatusInternalServerError)
		return
	}

	// Set SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no") // Disable nginx buffering

	requestedPath := r.URL.Query().Get("path")
	if requestedPath == "" {
		requestedPath = baseDir
	}

	validPath, err := validatePath(requestedPath)
	if err != nil {
		sendSSEError(w, fmt.Sprintf("Invalid path: %v", err))
		return
	}

	// The server-wide WriteTimeout would otherwise cut long streams; give this
	// response exactly as long as the analysis is allowed to run.
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(analyzeTimeout + 30*time.Second))

	ctx, cancel := context.WithTimeout(r.Context(), analyzeTimeout)
	defer cancel()

	log.Printf("Starting streaming analysis of %q (timeout: %v)", validPath, analyzeTimeout)
	started := time.Now()

	updateCh := make(chan StreamUpdate, 16)
	send := func(u StreamUpdate) bool {
		select {
		case updateCh <- u:
			return true
		case <-ctx.Done():
			return false
		}
	}

	go func() {
		defer close(updateCh)
		err := analyzeDirectoryStreaming(ctx, validPath, r.URL.Query().Get("fresh") == "1", send)
		if err == nil {
			return
		}
		var pe *partialError
		hasPartial := errors.As(err, &pe)
		switch {
		case errors.Is(err, context.DeadlineExceeded) && r.Context().Err() == nil:
			log.Printf("Streaming analysis of %q timed out after %v", validPath, analyzeTimeout)
			u := StreamUpdate{
				Type:    "error",
				Message: fmt.Sprintf("Scan stopped after the %v limit. Results so far are shown; drill into a subdirectory to scan less at once.", analyzeTimeout),
			}
			if hasPartial {
				u.Partial = true
				u.Analysis = pe.analysis
				u.Message = fmt.Sprintf("Scan stopped after the %v limit while sizing %q. Results so far are shown; open a subdirectory to scan less at once.", analyzeTimeout, pe.current)
			}
			// ctx is done, so send() would refuse. A blocking send is safe: the
			// handler drains updateCh until this goroutine closes it.
			updateCh <- u
		case r.Context().Err() != nil:
			log.Printf("Client left streaming analysis of %q after %v", validPath, time.Since(started).Round(time.Second))
		default:
			log.Printf("Error in streaming analysis of %q: %v", validPath, err)
			send(StreamUpdate{Type: "error", Message: fmt.Sprintf("Analysis error: %v", err)})
		}
	}()

	for update := range updateCh {
		data, err := json.Marshal(update)
		if err != nil {
			log.Printf("Error marshaling update: %v", err)
			continue
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			cancel()
			continue // drain until the producer closes the channel
		}
		flusher.Flush()
	}

	log.Printf("Finished streaming analysis of %q in %v", validPath, time.Since(started).Round(time.Second))
}

func sendSSEError(w http.ResponseWriter, message string) {
	data, _ := json.Marshal(StreamUpdate{
		Type:    "error",
		Message: message,
	})
	fmt.Fprintf(w, "data: %s\n\n", data)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w)
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

func main() {
	// Apply rate limiting middleware to analyze endpoints
	http.HandleFunc("/api/analyze", rateLimitMiddleware(analyzeHandler))
	http.HandleFunc("/api/analyze-stream", rateLimitMiddleware(analyzeStreamHandler))
	http.HandleFunc("/api/health", healthHandler)

	if v := os.Getenv("ANALYZE_TIMEOUT"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			log.Fatalf("Invalid ANALYZE_TIMEOUT %q: want a Go duration such as 15m", v)
		}
		analyzeTimeout = d
	}
	if v := os.Getenv("CACHE_TTL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < 0 {
			log.Fatalf("Invalid CACHE_TTL %q: want a Go duration such as 30m (0 disables)", v)
		}
		cacheTTL = d
	}
	if v := os.Getenv("SCAN_WORKERS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 256 {
			log.Fatalf("Invalid SCAN_WORKERS %q: want 1-256", v)
		}
		scanWorkers = n
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Add timeouts for security
	// WriteTimeout must be longer than analyzeTimeout to allow large directory analysis
	server := &http.Server{
		Addr:           ":" + port,
		ReadTimeout:    30 * time.Second,
		WriteTimeout:   analyzeTimeout + time.Minute, // the stream handler extends its own deadline
		IdleTimeout:    60 * time.Second,
		MaxHeaderBytes: 1 << 20, // 1 MB
	}

	log.Printf("Server starting on port %s (analyze timeout %v, cache TTL %v, %d scan workers)", port, analyzeTimeout, cacheTTL, scanWorkers)
	log.Fatal(server.ListenAndServe())
}
