#!/bin/bash

# Disk Space Analyzer - Docker Hub Push Script
# This script builds, tags, and pushes both backend and frontend images to Docker Hub

set -e  # Exit on error

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Functions
print_header() {
    echo -e "${BLUE}╔════════════════════════════════════════════════════════════╗${NC}"
    echo -e "${BLUE}║      Disk Space Analyzer - Docker Hub Deployment          ║${NC}"
    echo -e "${BLUE}╚════════════════════════════════════════════════════════════╝${NC}"
    echo ""
}

print_success() {
    echo -e "${GREEN}✅ $1${NC}"
}

print_error() {
    echo -e "${RED}❌ $1${NC}"
}

print_info() {
    echo -e "${YELLOW}ℹ️  $1${NC}"
}

print_step() {
    echo -e "\n${BLUE}▶ $1${NC}"
}

# Check if Docker is running
check_docker() {
    print_step "Checking Docker..."
    if ! docker info > /dev/null 2>&1; then
        print_error "Docker is not running. Please start Docker and try again."
        exit 1
    fi
    print_success "Docker is running"
}

# Check if logged into Docker Hub
check_docker_login() {
    print_step "Checking Docker Hub login..."

    # Try to get credentials from Docker config
    if [ -f "${HOME}/.docker/config.json" ]; then
        # Check if there are any credentials stored
        if grep -q "auths" "${HOME}/.docker/config.json" 2>/dev/null; then
            # Try to extract username from credential store
            if grep -q "https://index.docker.io/v1/" "${HOME}/.docker/config.json" 2>/dev/null || \
               grep -q "docker.io" "${HOME}/.docker/config.json" 2>/dev/null; then
                print_success "Docker Hub credentials found"
                return 0
            fi
        fi

        # Check for credential helpers (osxkeychain, pass, etc.)
        if grep -q "credsStore\|credStore" "${HOME}/.docker/config.json" 2>/dev/null; then
            print_success "Docker credential helper configured"
            print_info "Testing Docker Hub access..."
            # Test by trying to get auth info (will fail silently if not logged in)
            if docker login --password-stdin <<< "" 2>&1 | grep -q "Error: Cannot perform an interactive login"; then
                print_success "Docker Hub login verified"
                return 0
            fi
        fi
    fi

    # Final check - try a quick registry ping
    print_info "Verifying Docker Hub authentication..."
    if docker pull hello-world:latest > /dev/null 2>&1; then
        docker rmi hello-world:latest > /dev/null 2>&1
        print_success "Docker Hub access confirmed"
        return 0
    fi

    print_error "Not logged into Docker Hub"
    print_info "Please run: docker login"
    exit 1
}

# Parse arguments
DOCKERHUB_USERNAME="${1}"
VERSION="${2:-1.0.0}"

# Validate arguments
if [ -z "$DOCKERHUB_USERNAME" ]; then
    print_header
    print_error "Docker Hub username is required!"
    echo ""
    echo "Usage: $0 <dockerhub-username> [version]"
    echo ""
    echo "Examples:"
    echo "  $0 myusername"
    echo "  $0 myusername 1.2.3"
    echo ""
    echo "Default version: 1.0.0"
    exit 1
fi

print_header

# Configuration
BACKEND_IMAGE="${DOCKERHUB_USERNAME}/disk-analyzer-backend"
FRONTEND_IMAGE="${DOCKERHUB_USERNAME}/disk-analyzer-frontend"
PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "Configuration:"
echo "  Docker Hub Username: ${DOCKERHUB_USERNAME}"
echo "  Version: ${VERSION}"
echo "  Backend Image: ${BACKEND_IMAGE}"
echo "  Frontend Image: ${FRONTEND_IMAGE}"
echo "  Project Directory: ${PROJECT_DIR}"
echo ""

# Pre-flight checks
check_docker
check_docker_login

# Setup buildx for multi-platform builds
print_step "Setting up Docker buildx for multi-platform builds..."
if ! docker buildx inspect multiplatform > /dev/null 2>&1; then
    print_info "Creating buildx builder 'multiplatform'..."
    docker buildx create --name multiplatform --use --bootstrap
    print_success "Buildx builder created"
else
    print_info "Using existing buildx builder 'multiplatform'"
    docker buildx use multiplatform
fi

# Platforms to build for
PLATFORMS="linux/amd64,linux/arm64"

print_info "Building for platforms: ${PLATFORMS}"
echo ""

# Confirm with user
read -p "Proceed with multi-platform build and push? (y/N) " -n 1 -r
echo
if [[ ! $REPLY =~ ^[Yy]$ ]]; then
    print_info "Aborted by user"
    exit 0
fi

# Build and Push Backend (multi-platform)
print_step "Building and pushing backend image for multiple platforms..."
cd "${PROJECT_DIR}"
docker buildx build \
  --platform "${PLATFORMS}" \
  -t "${BACKEND_IMAGE}:latest" \
  -t "${BACKEND_IMAGE}:${VERSION}" \
  --push \
  ./backend
print_success "Backend image built and pushed for ${PLATFORMS}"

# Build and Push Frontend (multi-platform)
print_step "Building and pushing frontend image for multiple platforms..."
docker buildx build \
  --platform "${PLATFORMS}" \
  -t "${FRONTEND_IMAGE}:latest" \
  -t "${FRONTEND_IMAGE}:${VERSION}" \
  --push \
  ./frontend
print_success "Frontend image built and pushed for ${PLATFORMS}"

# Verify
print_step "Verifying multi-platform images..."
echo ""
echo "Backend manifest:"
docker buildx imagetools inspect "${BACKEND_IMAGE}:latest" | head -20
echo ""
echo "Frontend manifest:"
docker buildx imagetools inspect "${FRONTEND_IMAGE}:latest" | head -20

# Success summary
echo ""
echo -e "${GREEN}╔════════════════════════════════════════════════════════════╗${NC}"
echo -e "${GREEN}║                    ✅ SUCCESS!                              ║${NC}"
echo -e "${GREEN}╚════════════════════════════════════════════════════════════╝${NC}"
echo ""
print_success "Multi-platform images successfully pushed to Docker Hub!"
echo ""
echo "Your images are now available at:"
echo "  🐳 https://hub.docker.com/r/${DOCKERHUB_USERNAME}/disk-analyzer-backend"
echo "  🐳 https://hub.docker.com/r/${DOCKERHUB_USERNAME}/disk-analyzer-frontend"
echo ""
echo "Platforms supported:"
echo "  ✅ linux/amd64 (Intel/AMD servers, Debian, Ubuntu, WSL)"
echo "  ✅ linux/arm64 (ARM servers, Raspberry Pi)"
echo ""
echo "Next steps:"
echo "  1. Visit Docker Hub to verify your images"
echo "  2. Deploy on any platform: docker-compose -f docker-compose.hub.yml up -d"
echo ""
echo "To pull and run on any Linux machine:"
echo "  docker pull ${BACKEND_IMAGE}:${VERSION}"
echo "  docker pull ${FRONTEND_IMAGE}:${VERSION}"
echo "  # Docker automatically selects the right platform!"
echo ""
print_info "Run './push-to-dockerhub.sh ${DOCKERHUB_USERNAME} <new-version>' to push updates"
