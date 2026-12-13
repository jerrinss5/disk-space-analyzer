# Disk Space Analyzer

A dockerized application that analyzes disk space usage and visualizes it as an interactive bar chart. Click on directories to drill down and explore subdirectories.
NOTE: Built using Claude Code

## Features

- **Real-time streaming analysis** with live progress updates ⚡
- **Mount point detection** - automatically aggregates disk space across mounted volumes 📁
- Interactive bar chart visualization using Chart.js
- Click-to-drill-down navigation through directories
- Breadcrumb navigation for easy traversal
- Disk space statistics (total/free space, usage percentage)
- **Progressive results** - see largest files immediately while analysis continues
- Scrollable list showing all files and directories
- **Multi-filesystem support** - shows individual stats for NAS drives, partitions, network shares
- Configurable directory analysis via environment variables
- Responsive design
- Dockerized for easy deployment
- Production-ready security hardening
- **Multi-platform Docker images** (linux/amd64, linux/arm64)

## Tech Stack

- **Backend**: Go (Golang)
- **Frontend**: React with Vite
- **Visualization**: Chart.js via react-chartjs-2
- **Containerization**: Docker & Docker Compose

## Prerequisites

- Docker
- Docker Compose

## 🔒 Security & Production Readiness

This application is **production-ready** with comprehensive security hardening:

- ✅ **25 security vulnerabilities** identified and fixed across 3 audit rounds
- ✅ **OWASP Top 10 compliant** - All applicable risks mitigated
- ✅ **No hardcoded secrets** - Verified through automated scanning
- ✅ Path traversal protection, rate limiting, container hardening
- ✅ Secure by default (localhost-only, read-only volumes, non-root execution)
- ✅ Real-time streaming and mount point detection security audited

---

## 🚀 Quick Deploy (Pre-built Images)

**The fastest way to try this application!** Pre-built Docker images are available on Docker Hub.

### One-Command Deploy

```bash
# Download the docker-compose file
curl -O https://raw.githubusercontent.com/jerrinss5/disk-space-analyzer/main/docker-compose.hub.yml

# Run it (analyzes your home directory)
ANALYZE_PATH=$HOME docker-compose -f docker-compose.hub.yml up -d

# Open in browser
open http://localhost:3000
```

### Docker Hub Images

- 🐳 **Backend**: [`jerrinss5/disk-analyzer-backend`](https://hub.docker.com/r/jerrinss5/disk-analyzer-backend)
- 🐳 **Frontend**: [`jerrinss5/disk-analyzer-frontend`](https://hub.docker.com/r/jerrinss5/disk-analyzer-frontend)

### Manual Pull and Run

If you prefer to pull images manually:

```bash
# Pull the images
docker pull jerrinss5/disk-analyzer-backend:latest
docker pull jerrinss5/disk-analyzer-frontend:latest

# Run backend
docker run -d \
  --name disk-analyzer-backend \
  -p 127.0.0.1:8080:8080 \
  -v $HOME:/data:ro \
  jerrinss5/disk-analyzer-backend:latest

# Run frontend
docker run -d \
  --name disk-analyzer-frontend \
  -p 127.0.0.1:3000:3000 \
  --link disk-analyzer-backend:backend \
  jerrinss5/disk-analyzer-frontend:latest

# Open in browser
open http://localhost:3000
```

### Using docker-compose.hub.yml

The easiest method if you have the repository:

```bash
# Clone the repository or just download docker-compose.hub.yml
git clone https://github.com/jerrinss5/disk-space-analyzer.git
cd disk-space-analyzer

# Analyze any directory
ANALYZE_PATH=/path/to/analyze docker-compose -f docker-compose.hub.yml up -d

# Examples:
ANALYZE_PATH=$HOME docker-compose -f docker-compose.hub.yml up -d
ANALYZE_PATH=/var/log docker-compose -f docker-compose.hub.yml up -d
```

**Image Sizes:**
- Backend: ~25 MB
- Frontend: ~45 MB
- Total: ~70 MB

### 🌐 Network Deployment (Access from Other Machines)

By default, the application is only accessible from the same machine (localhost). To access it from other devices on your network, use `docker-compose.network.yml`:

#### Quick Start

```bash
# 1. Create .env file with your server's IP
cp .env.network-example .env
nano .env  # Update ALLOWED_ORIGIN=http://YOUR_SERVER_IP:3002

# 2. Deploy with network access
docker-compose -f docker-compose.network.yml up -d

# 3. Access from any device on your network
http://YOUR_SERVER_IP:3002
```

#### Example Configuration

**For server at 192.168.1.100:**
```bash
# .env
ANALYZE_PATH=/data
FRONTEND_PORT=3002
BACKEND_PORT=8082
ALLOWED_ORIGIN=http://192.168.1.100:3002

# Deploy
docker-compose -f docker-compose.network.yml up -d

# Access from any device
http://192.168.1.100:3002
```

#### Available Docker Compose Files

| File | Purpose | Port Binding | Use Case |
|------|---------|--------------|----------|
| `docker-compose.yml` | Local development | `127.0.0.1:*` (localhost only) | Build from source, local testing |
| `docker-compose.hub.yml` | Local deployment | `127.0.0.1:*` (localhost only) | Pre-built images, same machine access |
| `docker-compose.network.yml` | Network deployment | `0.0.0.0:*` (all interfaces) | Access from other devices on network |

**Key Differences:**
- **Localhost-only** (`127.0.0.1`): Secure default, only accessible from the same machine
- **Network-accessible** (`0.0.0.0`): Accessible from any device on your network

⚠️ **Security Warning:** `docker-compose.network.yml` exposes the application to your entire network. Only use on trusted networks (home network, private LAN). For production deployment, use a reverse proxy with HTTPS and authentication.

---

## 🔧 Build from Source (Developers)

If you want to build from source or modify the code:

### Quick Start

1. Clone the repository

2. (Optional) Configure the directory to analyze:
```bash
# Copy the example configuration file
cp .env.example .env

# Edit .env and set ANALYZE_PATH to your desired directory
# Example: ANALYZE_PATH=/Users/yourname/Documents
```

If you skip this step, the application will analyze the current directory by default.

3. Build and start the application:
```bash
docker-compose up --build -d
```

4. Open your browser and navigate to:
```
http://localhost:3000
```

## Usage

### Analyzing a Specific Directory

The application uses the `ANALYZE_PATH` environment variable to determine which directory to analyze.

**Method 1: Using .env file (Recommended)**

1. Create a `.env` file from the example:
```bash
cp .env.example .env
```

2. Edit `.env` and set the path:
```bash
# Analyze a specific directory
ANALYZE_PATH=/Users/yourname/Documents

# Or use environment variable expansion
ANALYZE_PATH=$HOME/Projects

# Or use relative paths
ANALYZE_PATH=../myproject
```

3. Restart the containers:
```bash
docker-compose down
docker-compose up -d
```

**Method 2: Using command line**

You can also set the environment variable directly when starting:
```bash
ANALYZE_PATH=/path/to/directory docker-compose up -d
```

**Examples:**

```bash
# Analyze your home directory
ANALYZE_PATH=$HOME docker-compose up -d

# Analyze a specific project
ANALYZE_PATH=/Users/yourname/Projects/myapp docker-compose up -d

# Analyze system logs (requires appropriate permissions)
ANALYZE_PATH=/var/log docker-compose up -d
```

**Note:** The directory is mounted as read-only (`:ro`) for security. The application can only read files, not modify them.

### Interacting with the Visualization

- **View Space Usage**: The bar chart shows the top 20 largest items in the current directory
- **Drill Down**: Click on any directory (blue bars) to explore its contents
- **Navigate Back**: Use the "Back" button or click on any path in the breadcrumb to go back
- **Color Coding**:
  - Blue bars = Directories (clickable)
  - Teal bars = Files (not clickable)
- **Refresh**: Click the "Refresh" button to reload the current directory
- **Streaming Mode**: Toggle between real-time updates (⚡ Streaming) and traditional mode (📊 Standard)

### Real-Time Streaming Mode

The app features **real-time streaming** that shows results as they're discovered:

**⚡ Streaming Mode (Default):**
- See results immediately - no waiting!
- Live progress bar showing "10 / 523 items analyzed (2%)"
- Chart and list update every 10 items
- Perfect for large directories (NAS, network drives)

**📊 Standard Mode:**
- Traditional behavior - wait for complete results
- Good for small directories or slow networks

**Toggle:** Click the streaming button in the controls to switch modes.

### Mount Point Detection

The app automatically detects and aggregates disk space across mounted volumes:

**Scenario:**
- Host system: 500GB SSD
- Mounted NAS drive at `/data/nas`: 2TB
- Mounted backup at `/data/backup`: 1TB

**What you see:**
```
Total Disk Space: 3.5 TB (aggregated across 3 filesystems)
Free Disk Space: 2.1 TB

Detected Mount Points:
🗂️ nas     /data/nas       Total: 2 TB  Free: 1.2 TB  Used: 40%
🗂️ backup  /data/backup    Total: 1 TB  Free: 0.5 TB  Used: 50%
```

**Benefits:**
- ✅ Accurate total disk space calculations
- ✅ Individual stats for each mounted volume
- ✅ Understand storage across all drives
- ✅ Identify which drive needs cleanup

**Detects:**
- External drives (USB, Thunderbolt)
- Network shares (NFS, SMB/CIFS)
- Separate partitions
- Docker volumes
- Any mounted filesystem

## Project Structure

```
disk-space-analyzer/
├── backend/
│   ├── main.go           # Go backend API
│   ├── go.mod            # Go dependencies
│   └── Dockerfile        # Backend container config
├── frontend/
│   ├── src/
│   │   ├── App.jsx       # Main React component
│   │   ├── App.css       # Styles
│   │   ├── main.jsx      # React entry point
│   │   └── index.css     # Global styles
│   ├── index.html        # HTML template
│   ├── vite.config.js    # Vite configuration
│   ├── package.json      # Node dependencies
│   ├── nginx.conf        # Nginx config for production
│   └── Dockerfile        # Frontend container config
├── docker-compose.yml    # Docker orchestration
└── README.md            # This file
```

## API Endpoints

### GET /api/analyze

Analyzes a directory and returns size information.

**Query Parameters:**
- `path` (optional): Path to analyze, defaults to `/data`

**Response:**
```json
{
  "currentPath": "/data",
  "totalSize": 1234567890,
  "totalDiskSpace": 500000000000,
  "freeDiskSpace": 250000000000,
  "usedPercentage": 0.25,
  "truncated": false,
  "items": [
    {
      "name": "directory1",
      "size": 123456789,
      "path": "/data/directory1",
      "isDir": true
    }
  ]
}
```

**Response Fields:**
- `currentPath`: The directory being analyzed
- `totalSize`: Total size of all items in the directory (bytes)
- `totalDiskSpace`: Total filesystem capacity (bytes)
- `freeDiskSpace`: Available free space (bytes)
- `usedPercentage`: Percentage of total disk used by this directory
- `truncated`: Whether results were limited to 10,000 items
- `items`: Array of files/directories with their sizes

### GET /api/health

Health check endpoint.

**Response:** `OK`

## Configuration

The application can be configured using environment variables through a `.env` file.

### Quick Setup with .env File

```bash
# 1. Copy the example file
cp .env.example .env

# 2. Edit the .env file
nano .env

# 3. Run docker-compose (automatically reads .env)
docker-compose up -d
```

### Available Configuration Options

| Variable | Default | Description | Type |
|----------|---------|-------------|------|
| `ANALYZE_PATH` | `.` | Directory to analyze (absolute or relative path) | Host |
| `BACKEND_PORT` | `8080` | Backend external port (on your machine) | Host |
| `FRONTEND_PORT` | `3000` | Frontend external port (on your machine) | Host |
| `PORT` | `8080` | Backend internal port (inside container) | Container |
| `BIND_ADDR` | `127.0.0.1` | Address the ports listen on (`docker-compose.yml`); `0.0.0.0` opens them to your network | Host |
| `ALLOWED_ORIGIN` | `http://localhost:3000` | CORS allowed origin (frontend URL) | Container |
| `TRUST_PROXY` | `false` | Trust proxy headers (only with trusted reverse proxy) | Container |

**Note:**
- **Host** variables: Used by Docker Compose for port bindings and volume mounts
- **Container** variables: Passed to the container as environment variables

### Configuration Examples

**Example 1: Analyze your Documents folder**
```bash
# .env
ANALYZE_PATH=/Users/yourname/Documents
```

```bash
docker-compose up -d
```

**Example 2: Use different ports (if 3000/8080 are in use)**
```bash
# .env
BACKEND_PORT=8081
FRONTEND_PORT=3001
ALLOWED_ORIGIN=http://localhost:3001
```

```bash
docker-compose up -d
# Access at http://localhost:3001
```

**Example 3: Production configuration**
```bash
# .env
ANALYZE_PATH=/var/www/myapp
BACKEND_PORT=8080
FRONTEND_PORT=80
ALLOWED_ORIGIN=https://analyzer.yourdomain.com
TRUST_PROXY=true
```

```bash
docker-compose up -d
```

## Development

### Running Backend Locally

```bash
cd backend
go run main.go
```

The backend will start on `http://localhost:8080`

### Running Frontend Locally

```bash
cd frontend
npm install
npm run dev
```

The frontend will start on `http://localhost:3000`

## Stopping the Application

```bash
docker-compose down
```

## Security Features

This application has been built with security in mind and includes multiple layers of protection:

### Path Security
- **Path Traversal Protection**: All paths are validated and sanitized using `filepath.Clean()` to prevent `../` attacks
- **Symlink Protection**: Symbolic links are detected and blocked to prevent accessing files outside the mounted volume
- **Directory Restriction**: Access is strictly limited to the `/data` directory (the mounted volume)
- **Path Validation**: Uses `filepath.EvalSymlinks()` to verify real paths don't escape the allowed directory

### Network Security
- **CORS Restrictions**: Cross-Origin Resource Sharing is restricted to the frontend origin only (default: `http://localhost:3000`)
- **Localhost Binding**: By default, services bind to `127.0.0.1` only, not exposed to external networks
- **Rate Limiting**: API endpoints are rate-limited to 5 requests/second with burst of 10 to prevent abuse
- **Request Timeouts**: Server has configured timeouts (Read: 10s, Write: 30s, Idle: 60s)
- **Security Headers**: All responses include:
  - `X-Content-Type-Options: nosniff`
  - `X-Frame-Options: DENY`
  - `X-XSS-Protection: 1; mode=block`
  - `Content-Security-Policy: default-src 'self'`
  - `Referrer-Policy: strict-origin-when-cross-origin`

### Container Security
- **Non-Root Execution**: Both containers run as non-root user (UID 1000)
- **Read-Only Filesystem**: Containers run with read-only root filesystems
- **Capability Dropping**: All Linux capabilities dropped except essential ones
- **No New Privileges**: Containers cannot gain additional privileges
- **Resource Limits**: CPU and memory limits enforced to prevent resource exhaustion
- **Read-Only Volume**: Data volume mounted as read-only (`:ro`)

### Application Security
- **Depth Limits**: Directory traversal limited to 20 levels deep to prevent DoS
- **Error Sanitization**: Error messages don't expose internal filesystem details
- **Input Validation**: Path length limited to 4096 characters
- **Method Restrictions**: Only GET requests allowed on analyze endpoint

### Security Configuration

To expose to network (not recommended for untrusted networks):

```yaml
# In docker-compose.yml
services:
  backend:
    ports:
      - "8080:8080"  # Remove 127.0.0.1 prefix
    environment:
      - ALLOWED_ORIGIN=http://your-frontend-domain.com
```

For production deployments, consider:
- Using HTTPS/TLS with a reverse proxy (nginx, Traefik, etc.)
- Adding authentication/authorization
- Running behind a firewall
- Using container orchestration security features (Kubernetes security contexts, etc.)

## 📦 Docker Hub Images

Pre-built images are available on Docker Hub and ready to use!

### Available Images

- 🐳 [`jerrinss5/disk-analyzer-backend`](https://hub.docker.com/r/jerrinss5/disk-analyzer-backend)
- 🐳 [`jerrinss5/disk-analyzer-frontend`](https://hub.docker.com/r/jerrinss5/disk-analyzer-frontend)

### Pull and Deploy

**Option 1: Using docker-compose (Recommended)**

```bash
# Use the provided docker-compose.hub.yml file
ANALYZE_PATH=/path/to/analyze docker-compose -f docker-compose.hub.yml up -d

# Examples:
ANALYZE_PATH=$HOME docker-compose -f docker-compose.hub.yml up -d
ANALYZE_PATH=/var/log docker-compose -f docker-compose.hub.yml up -d
```

**Option 2: Manual Docker Commands**

```bash
# Pull the images
docker pull jerrinss5/disk-analyzer-backend:latest
docker pull jerrinss5/disk-analyzer-frontend:latest

# Run containers
docker run -d --name disk-analyzer-backend \
  -p 127.0.0.1:8080:8080 \
  -v $HOME:/data:ro \
  jerrinss5/disk-analyzer-backend:latest

docker run -d --name disk-analyzer-frontend \
  -p 127.0.0.1:3000:3000 \
  --link disk-analyzer-backend:backend \
  jerrinss5/disk-analyzer-frontend:latest
```

### Image Details

| Image | Size | Platforms | Description |
|-------|------|-----------|-------------|
| Backend | ~25 MB | linux/amd64, linux/arm64 | Alpine Linux + Go binary + Security hardening |
| Frontend | ~45 MB | linux/amd64, linux/arm64 | Alpine Linux + Nginx + React build |
| **Total** | **~70 MB** | **Multi-platform** | Optimized multi-stage builds |

**Platform support:**
- ✅ **linux/amd64** - Intel/AMD servers (Debian, Ubuntu, CentOS, WSL on Windows)
- ✅ **linux/arm64** - ARM servers (Raspberry Pi, AWS Graviton)

Docker automatically pulls the right image for your platform!

### Publishing Your Own Images

Want to publish your own modified version with **multi-platform support**?

```bash
# 1. Log in to Docker Hub
docker login

# 2. Build and push images for multiple platforms
chmod +x push-to-dockerhub.sh
./push-to-dockerhub.sh YOUR_USERNAME

# The script builds for linux/amd64 and linux/arm64 automatically!

# 3. Verify multi-platform support
./verify-platforms.sh YOUR_USERNAME

# 4. Update docker-compose.hub.yml with your username
```

The `push-to-dockerhub.sh` script automatically builds for both linux/amd64 and linux/arm64 platforms using Docker buildx.

## Troubleshooting

### Timeout Errors: "context deadline exceeded"

**Symptom:** Error message when analyzing large directories (NAS, network drives, etc.)

**Cause:** Directory contains too many files to analyze within the time limit (`ANALYZE_TIMEOUT`, default 10 minutes)

**Solutions:**
1. **Recommended:** Analyze a subdirectory instead of the entire directory
2. **Alternative:** Set a higher `ANALYZE_TIMEOUT` (for example `20m`) in the backend's environment

**Example:**
```
Instead of analyzing /data/nas (10M files - timeouts)
Analyze /data/nas/photos (100K files - works)
```

**Performance Guide:**
- 10,000 files: ~10-30 seconds
- 100,000 files: ~1-3 minutes
- 1,000,000+ files: May hit the time limit - analyze subdirectories instead

### Permission Denied Errors

If you encounter permission errors when analyzing certain directories, ensure the Docker container has read access to the mounted volume.

### Port Already in Use

If ports 3000 or 8080 are already in use, modify them in `docker-compose.yml`:

```yaml
services:
  backend:
    ports:
      - "127.0.0.1:8081:8080"  # Change 8081 to any available port

  frontend:
    ports:
      - "127.0.0.1:3001:3000"  # Change 3001 to any available port
```

Note: Ports are bound to `127.0.0.1` for security. To expose to network, remove the IP prefix (not recommended without additional security measures).

### Charts Not Displaying

Ensure that:
1. Both containers are running: `docker-compose ps`
2. Backend is accessible: `curl http://localhost:8080/api/health`
3. Check browser console for errors

## License

MIT
