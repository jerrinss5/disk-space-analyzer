#!/bin/bash

# Verify Multi-Platform Support Script
# This script checks if Docker images support multiple platforms

set -e

# Colors
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m'

# Default username
DOCKERHUB_USERNAME="${1:-jerrinss5}"

echo -e "${BLUE}╔════════════════════════════════════════════════════════════╗${NC}"
echo -e "${BLUE}║      Multi-Platform Support Verification                   ║${NC}"
echo -e "${BLUE}╚════════════════════════════════════════════════════════════╝${NC}"
echo ""
echo "Checking images for: ${DOCKERHUB_USERNAME}"
echo ""

# Backend image
BACKEND_IMAGE="${DOCKERHUB_USERNAME}/disk-analyzer-backend:latest"
echo -e "${YELLOW}▶ Backend Image: ${BACKEND_IMAGE}${NC}"
echo ""

if docker buildx imagetools inspect "${BACKEND_IMAGE}" > /dev/null 2>&1; then
    BACKEND_PLATFORMS=$(docker buildx imagetools inspect "${BACKEND_IMAGE}" | grep "Platform:" | awk '{print $2}')

    echo "Supported platforms:"
    echo "${BACKEND_PLATFORMS}" | while read -r platform; do
        if [[ $platform == *"amd64"* ]]; then
            echo -e "  ✅ ${GREEN}$platform${NC} (Intel/AMD - Debian, Ubuntu, most servers)"
        elif [[ $platform == *"arm64"* ]]; then
            echo -e "  ✅ ${GREEN}$platform${NC} (ARM - Raspberry Pi, AWS Graviton)"
        else
            echo -e "  ✅ ${GREEN}$platform${NC}"
        fi
    done

    # Check for required platforms
    if echo "${BACKEND_PLATFORMS}" | grep -q "linux/amd64"; then
        echo -e "\n  ${GREEN}✓ linux/amd64 support: YES${NC}"
    else
        echo -e "\n  ${RED}✗ linux/amd64 support: NO${NC}"
    fi

    if echo "${BACKEND_PLATFORMS}" | grep -q "linux/arm64"; then
        echo -e "  ${GREEN}✓ linux/arm64 support: YES${NC}"
    else
        echo -e "  ${YELLOW}⚠ linux/arm64 support: NO${NC}"
    fi
else
    echo -e "${RED}✗ Could not inspect image${NC}"
    echo "  Make sure the image exists on Docker Hub"
fi

echo ""
echo "─────────────────────────────────────────────────────────────"
echo ""

# Frontend image
FRONTEND_IMAGE="${DOCKERHUB_USERNAME}/disk-analyzer-frontend:latest"
echo -e "${YELLOW}▶ Frontend Image: ${FRONTEND_IMAGE}${NC}"
echo ""

if docker buildx imagetools inspect "${FRONTEND_IMAGE}" > /dev/null 2>&1; then
    FRONTEND_PLATFORMS=$(docker buildx imagetools inspect "${FRONTEND_IMAGE}" | grep "Platform:" | awk '{print $2}')

    echo "Supported platforms:"
    echo "${FRONTEND_PLATFORMS}" | while read -r platform; do
        if [[ $platform == *"amd64"* ]]; then
            echo -e "  ✅ ${GREEN}$platform${NC} (Intel/AMD - Debian, Ubuntu, most servers)"
        elif [[ $platform == *"arm64"* ]]; then
            echo -e "  ✅ ${GREEN}$platform${NC} (ARM - Raspberry Pi, AWS Graviton)"
        else
            echo -e "  ✅ ${GREEN}$platform${NC}"
        fi
    done

    # Check for required platforms
    if echo "${FRONTEND_PLATFORMS}" | grep -q "linux/amd64"; then
        echo -e "\n  ${GREEN}✓ linux/amd64 support: YES${NC}"
    else
        echo -e "\n  ${RED}✗ linux/amd64 support: NO${NC}"
    fi

    if echo "${FRONTEND_PLATFORMS}" | grep -q "linux/arm64"; then
        echo -e "  ${GREEN}✓ linux/arm64 support: YES${NC}"
    else
        echo -e "  ${YELLOW}⚠ linux/arm64 support: NO${NC}"
    fi
else
    echo -e "${RED}✗ Could not inspect image${NC}"
    echo "  Make sure the image exists on Docker Hub"
fi

echo ""
echo "─────────────────────────────────────────────────────────────"
echo ""

# Summary
echo -e "${BLUE}Summary:${NC}"
echo ""

BACKEND_OK=false
FRONTEND_OK=false

if docker buildx imagetools inspect "${BACKEND_IMAGE}" 2>&1 | grep -q "linux/amd64"; then
    BACKEND_OK=true
fi

if docker buildx imagetools inspect "${FRONTEND_IMAGE}" 2>&1 | grep -q "linux/amd64"; then
    FRONTEND_OK=true
fi

if $BACKEND_OK && $FRONTEND_OK; then
    echo -e "${GREEN}✅ Images are multi-platform compatible!${NC}"
    echo ""
    echo "Your images will work on:"
    echo "  ✅ Debian (amd64)"
    echo "  ✅ Ubuntu (amd64)"
    echo "  ✅ CentOS/RHEL (amd64)"
    echo "  ✅ Windows WSL (amd64)"
    echo "  ✅ Most cloud VMs (amd64)"

    if docker buildx imagetools inspect "${BACKEND_IMAGE}" 2>&1 | grep -q "linux/arm64"; then
        echo "  ✅ Raspberry Pi (arm64)"
        echo "  ✅ ARM servers (arm64)"
    fi
else
    echo -e "${RED}❌ Images are NOT multi-platform compatible${NC}"
    echo ""
    echo "To fix, rebuild and push with multi-platform support:"
    echo "  ./push-to-dockerhub.sh ${DOCKERHUB_USERNAME}"
fi

echo ""
echo "─────────────────────────────────────────────────────────────"
echo ""

# Detailed manifest
read -p "Show detailed manifest? (y/N) " -n 1 -r
echo
if [[ $REPLY =~ ^[Yy]$ ]]; then
    echo ""
    echo -e "${YELLOW}Backend Detailed Manifest:${NC}"
    docker buildx imagetools inspect "${BACKEND_IMAGE}"
    echo ""
    echo -e "${YELLOW}Frontend Detailed Manifest:${NC}"
    docker buildx imagetools inspect "${FRONTEND_IMAGE}"
fi

echo ""
echo "Done!"
