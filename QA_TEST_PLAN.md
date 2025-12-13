# QA Test Plan - Disk Space Analyzer

## Test Environment Setup

```bash
cd /Users/jerrin/Documents/Code/disk-space-analyzer
docker-compose build --no-cache
docker-compose up -d
```

## Functional Tests

### Test 1: Basic Functionality
**Objective**: Verify application starts and serves requests

```bash
# Check containers are running
docker-compose ps

# Expected: Both backend and frontend running

# Test health endpoint
curl -v http://localhost:8080/api/health

# Expected: HTTP 200 OK with security headers
```

**Expected Security Headers**:
- `X-Content-Type-Options: nosniff`
- `X-Frame-Options: DENY`
- `X-XSS-Protection: 1; mode=block`
- `Content-Security-Policy: default-src 'self'`
- `Access-Control-Allow-Origin: http://localhost:3000`

### Test 2: Directory Analysis
**Objective**: Verify disk space analysis works

```bash
# Analyze root directory
curl -v "http://localhost:8080/api/analyze?path=/data"

# Expected: JSON response with currentPath, totalSize, items[], truncated
# Response should include security headers
```

**Verify Response Structure**:
```json
{
  "currentPath": "/data",
  "totalSize": 1234567890,
  "items": [
    {
      "name": "backend",
      "size": 123456,
      "path": "/data/backend",
      "isDir": true
    }
  ],
  "truncated": false
}
```

### Test 3: Subdirectory Navigation
**Objective**: Verify drill-down functionality

```bash
# Access subdirectory
curl "http://localhost:8080/api/analyze?path=/data/backend"

# Expected: HTTP 200 with backend directory contents
```

### Test 4: Frontend Access
**Objective**: Verify frontend loads

```bash
# Access frontend
curl -v http://localhost:3000/

# Expected: HTTP 200 with HTML content
# Security headers should be present
```

## Security Tests

### Test 5: Path Traversal Prevention
**Objective**: Verify path traversal attacks are blocked

```bash
# Test 1: Parent directory traversal
curl "http://localhost:8080/api/analyze?path=/data/../etc/passwd"
# Expected: HTTP 403 "Invalid path"

# Test 2: Absolute path outside /data
curl "http://localhost:8080/api/analyze?path=/etc/passwd"
# Expected: HTTP 403 "Invalid path"

# Test 3: Multiple parent traversals
curl "http://localhost:8080/api/analyze?path=/data/../../../../../../etc/passwd"
# Expected: HTTP 403 "Invalid path"

# Test 4: URL encoded traversal
curl "http://localhost:8080/api/analyze?path=/data/%2e%2e/etc/passwd"
# Expected: HTTP 403 "Invalid path"

# Test 5: Null bytes
curl "http://localhost:8080/api/analyze?path=/data%00/etc/passwd"
# Expected: HTTP 403 "Invalid path"
```

### Test 6: Symlink Protection
**Objective**: Verify symlinks cannot escape /data

```bash
# Create test symlink in mounted volume
cd /Users/jerrin/Documents/Code/disk-space-analyzer
ln -s /etc/passwd test-symlink
ln -s /etc test-dir-symlink

# Try to access symlink
curl "http://localhost:8080/api/analyze?path=/data/test-symlink"
# Expected: HTTP 403 "Invalid path" OR symlink not listed in directory

# Cleanup
rm test-symlink test-dir-symlink
```

### Test 7: Rate Limiting
**Objective**: Verify per-IP rate limiting works

```bash
# Send rapid requests
for i in {1..15}; do
  echo "Request $i"
  curl -w "\nStatus: %{http_code}\n" "http://localhost:8080/api/analyze"
  sleep 0.1
done

# Expected:
# - First ~10 requests: HTTP 200
# - After burst exhausted: HTTP 429 "Rate limit exceeded"
# - After 1 second: Requests allowed again (5/second refill)
```

### Test 8: Rate Limiting Per-IP Isolation
**Objective**: Verify one IP doesn't affect another

**Note**: This test requires docker-compose to expose ports to 0.0.0.0 temporarily

```bash
# From one machine/container
while true; do curl http://localhost:8080/api/analyze; done &

# From another machine (different IP)
curl http://localhost:8080/api/analyze
# Expected: Should NOT be rate limited
```

### Test 9: X-Forwarded-For Spoofing Prevention
**Objective**: Verify header spoofing doesn't bypass rate limiting

```bash
# With TRUST_PROXY=false (default)
for i in {1..15}; do
  curl -H "X-Forwarded-For: 1.2.3.$i" "http://localhost:8080/api/analyze" -w "%{http_code}\n" -o /dev/null
done

# Expected: All requests rate limited based on real IP (127.0.0.1)
# Not based on spoofed IPs
```

### Test 10: CORS Policy
**Objective**: Verify CORS restrictions

```bash
# From disallowed origin
curl -H "Origin: http://evil.com" -v "http://localhost:8080/api/analyze"

# Expected: Access-Control-Allow-Origin: http://localhost:3000
# (NOT http://evil.com or *)
```

### Test 11: HTTP Method Restrictions
**Objective**: Verify only GET is allowed

```bash
# POST request
curl -X POST "http://localhost:8080/api/analyze"
# Expected: HTTP 405 "Method not allowed"

# PUT request
curl -X PUT "http://localhost:8080/api/analyze"
# Expected: HTTP 405 "Method not allowed"

# DELETE request
curl -X DELETE "http://localhost:8080/api/analyze"
# Expected: HTTP 405 "Method not allowed"

# GET request
curl -X GET "http://localhost:8080/api/analyze"
# Expected: HTTP 200 (works)
```

### Test 12: Request Timeout
**Objective**: Verify long-running requests timeout

```bash
# Create directory with many files (takes > 25s to scan)
mkdir -p /Users/jerrin/Documents/Code/disk-space-analyzer/timeout-test
cd /Users/jerrin/Documents/Code/disk-space-analyzer/timeout-test
for i in {1..100000}; do touch file$i; done

# Request analysis
curl "http://localhost:8080/api/analyze?path=/data/timeout-test"

# Expected: HTTP 408 "Request timeout or cancelled" (if takes > 25s)

# Cleanup
rm -rf /Users/jerrin/Documents/Code/disk-space-analyzer/timeout-test
```

### Test 13: Path Length Validation
**Objective**: Verify path length limits

```bash
# Generate 5000 character path
LONG_PATH="/data/$(python3 -c 'print("a" * 5000)')"
curl "http://localhost:8080/api/analyze?path=$LONG_PATH"

# Expected: HTTP 403 "Invalid path"
```

### Test 14: Integer Overflow Protection
**Objective**: Verify size calculations don't overflow

**Note**: This is validated in code review - creating files > 9EB is impractical

```bash
# Verify response sizes are positive
curl "http://localhost:8080/api/analyze?path=/data" | jq '.totalSize'

# Expected: Positive integer, not negative
```

### Test 15: Memory Limits - Large Directory
**Objective**: Verify 10K item limit prevents OOM

```bash
# Create directory with 15,000 files
mkdir -p /Users/jerrin/Documents/Code/disk-space-analyzer/large-dir
cd /Users/jerrin/Documents/Code/disk-space-analyzer/large-dir
for i in {1..15000}; do touch file$i; done

# Request analysis
curl "http://localhost:8080/api/analyze?path=/data/large-dir" | jq '.truncated'

# Expected: "truncated": true
# Expected: items.length <= 10000

# Cleanup
rm -rf /Users/jerrin/Documents/Code/disk-space-analyzer/large-dir
```

### Test 16: Log Injection Prevention
**Objective**: Verify newlines in paths don't inject logs

```bash
# Try to inject newline in path
curl "http://localhost:8080/api/analyze?path=/data%0A[CRITICAL]%20Fake%20alert"

# Check backend logs
docker logs disk-analyzer-backend 2>&1 | tail -20

# Expected: Path should be quoted in logs, not causing false alerts
# Should see: Invalid path request from "127.0.0.1": "/data\n[CRITICAL] Fake alert"
```

### Test 17: Security Headers on Static Files
**Objective**: Verify nginx adds security headers to all responses

```bash
curl -v http://localhost:3000/index.html

# Expected headers:
# X-Content-Type-Options: nosniff
# X-Frame-Options: DENY
# X-XSS-Protection: 1; mode=block
# Content-Security-Policy: (present)
```

### Test 18: Server Version Disclosure
**Objective**: Verify server version is hidden

```bash
curl -v http://localhost:3000/ 2>&1 | grep -i "Server:"

# Expected: Should NOT show "nginx/1.x.x"
# Should show "Server: nginx" (without version) or header absent
```

### Test 19: Container Non-Root Execution
**Objective**: Verify containers run as non-root

```bash
# Check backend
docker exec disk-analyzer-backend whoami
# Expected: appuser

docker exec disk-analyzer-backend id
# Expected: uid=1000(appuser) gid=1000(appuser)

# Check frontend
docker exec disk-analyzer-frontend whoami
# Expected: appuser

docker exec disk-analyzer-frontend id
# Expected: uid=1000(appuser) gid=1000(appuser)
```

### Test 20: Read-Only Filesystem
**Objective**: Verify containers can't write to filesystem

```bash
# Try to write to backend container
docker exec disk-analyzer-backend touch /test-write
# Expected: Error - Read-only file system

# Try to write to frontend container
docker exec disk-analyzer-frontend touch /test-write
# Expected: Error - Read-only file system

# Verify /tmp is writable (tmpfs mount)
docker exec disk-analyzer-backend touch /tmp/test
docker exec disk-analyzer-backend ls /tmp/test
# Expected: Success
```

## Performance Tests

### Test 21: Concurrent Requests
**Objective**: Verify application handles concurrent load

```bash
# Send 50 concurrent requests
for i in {1..50}; do
  curl "http://localhost:8080/api/analyze?path=/data" &
done
wait

# Expected: All requests complete without crashes
# Some may be rate limited (429) but server stays up
```

### Test 22: Memory Usage Under Load
**Objective**: Verify memory limits are enforced

```bash
# Monitor container memory
docker stats disk-analyzer-backend --no-stream

# Expected: Memory usage stays under 512M limit
```

## Edge Cases

### Test 23: Empty Directory
**Objective**: Verify empty directories are handled

```bash
mkdir -p /Users/jerrin/Documents/Code/disk-space-analyzer/empty-dir
curl "http://localhost:8080/api/analyze?path=/data/empty-dir"

# Expected: HTTP 200 with empty items array
# {"currentPath": "/data/empty-dir", "totalSize": 0, "items": [], "truncated": false}

rm -rf /Users/jerrin/Documents/Code/disk-space-analyzer/empty-dir
```

### Test 24: Special Characters in Filenames
**Objective**: Verify special characters are handled

```bash
cd /Users/jerrin/Documents/Code/disk-space-analyzer
touch "file with spaces.txt"
touch "file-with-dashes.txt"
touch "file_with_underscores.txt"

curl "http://localhost:8080/api/analyze?path=/data"

# Expected: Files appear in response with proper names

rm "file with spaces.txt" "file-with-dashes.txt" "file_with_underscores.txt"
```

### Test 25: Non-Existent Path
**Objective**: Verify non-existent paths are handled

```bash
curl "http://localhost:8080/api/analyze?path=/data/does-not-exist"

# Expected: HTTP 403 "Invalid path"
```

### Test 26: Permission Denied
**Objective**: Verify inaccessible directories are handled gracefully

**Note**: This test requires creating a directory the container can't read

```bash
# This would require specific setup based on mounted volume permissions
# In practice, files the container can't access are skipped
```

## Cleanup

```bash
# Stop containers
docker-compose down

# Remove test files
cd /Users/jerrin/Documents/Code/disk-space-analyzer
rm -f test-* 2>/dev/null
rm -rf timeout-test large-dir empty-dir 2>/dev/null
```

## Test Results Template

| Test # | Test Name | Status | Notes |
|--------|-----------|--------|-------|
| 1 | Basic Functionality | ⏳ | |
| 2 | Directory Analysis | ⏳ | |
| 3 | Subdirectory Navigation | ⏳ | |
| 4 | Frontend Access | ⏳ | |
| 5 | Path Traversal Prevention | ⏳ | |
| 6 | Symlink Protection | ⏳ | |
| 7 | Rate Limiting | ⏳ | |
| 8 | Rate Limiting Isolation | ⏳ | |
| 9 | XFF Spoofing Prevention | ⏳ | |
| 10 | CORS Policy | ⏳ | |
| 11 | HTTP Method Restrictions | ⏳ | |
| 12 | Request Timeout | ⏳ | |
| 13 | Path Length Validation | ⏳ | |
| 14 | Integer Overflow Protection | ⏳ | |
| 15 | Memory Limits | ⏳ | |
| 16 | Log Injection Prevention | ⏳ | |
| 17 | Security Headers (Static) | ⏳ | |
| 18 | Server Version Disclosure | ⏳ | |
| 19 | Non-Root Execution | ⏳ | |
| 20 | Read-Only Filesystem | ⏳ | |
| 21 | Concurrent Requests | ⏳ | |
| 22 | Memory Usage | ⏳ | |
| 23 | Empty Directory | ⏳ | |
| 24 | Special Characters | ⏳ | |
| 25 | Non-Existent Path | ⏳ | |
| 26 | Permission Denied | ⏳ | |

## Expected Results Summary

- ✅ All security vulnerabilities fixed
- ✅ Application functions correctly
- ✅ No regressions introduced
- ✅ Edge cases handled gracefully
- ✅ Performance within acceptable limits
- ✅ Security controls don't break functionality
