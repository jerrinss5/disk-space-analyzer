# Disk Space Analyzer

A dockerized application that analyzes disk space usage and visualizes it as an interactive bar chart. Click on directories to drill down and explore subdirectories.
NOTE: Built using Claude Code

## Features

- Real-time disk space analysis
- Interactive bar chart visualization using Chart.js
- Click-to-drill-down navigation through directories
- Breadcrumb navigation for easy traversal
- Disk space statistics (total/free space, usage percentage)
- Configurable directory analysis via environment variables
- Responsive design
- Dockerized for easy deployment
- Production-ready security hardening

## Tech Stack

- **Backend**: Go (Golang)
- **Frontend**: React with Vite
- **Visualization**: Chart.js via react-chartjs-2
- **Containerization**: Docker & Docker Compose

## Prerequisites

- Docker
- Docker Compose

## Quick Start

1. Clone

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

The application can be configured using environment variables. The easiest way is to create a `.env` file:

```bash
cp .env.example .env
```

### Available Configuration Options

| Variable | Default | Description |
|----------|---------|-------------|
| `ANALYZE_PATH` | `.` | Directory to analyze (absolute or relative path) |
| `PORT` | `8080` | Backend API server port |
| `ALLOWED_ORIGIN` | `http://localhost:3000` | CORS allowed origin (frontend URL) |
| `TRUST_PROXY` | `false` | Trust proxy headers (set to `true` only behind trusted proxy) |

### Configuration Examples

**Analyze your Documents folder:**
```bash
# .env file
ANALYZE_PATH=/Users/yourname/Documents
```

**Run on different ports:**
```bash
# .env file
PORT=9000
ALLOWED_ORIGIN=http://localhost:4000
```

Then update docker-compose.yml ports accordingly:
```yaml
backend:
  ports:
    - "127.0.0.1:9000:9000"
frontend:
  ports:
    - "127.0.0.1:4000:3000"
```

**Production configuration:**
```bash
# .env file
ANALYZE_PATH=/var/www/myapp
ALLOWED_ORIGIN=https://analyzer.yourdomain.com
TRUST_PROXY=true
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

## Troubleshooting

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
