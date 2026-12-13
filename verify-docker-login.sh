#!/bin/bash

# Verify Docker Hub Login Script
# Works with modern Docker Desktop versions

set -e

# Colors
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

echo -e "${BLUE}╔════════════════════════════════════════════════════════════╗${NC}"
echo -e "${BLUE}║           Docker Hub Login Verification                    ║${NC}"
echo -e "${BLUE}╚════════════════════════════════════════════════════════════╝${NC}"
echo ""

# Check 1: Docker config file exists
echo -e "${YELLOW}▶ Checking Docker configuration...${NC}"
if [ ! -f "${HOME}/.docker/config.json" ]; then
    echo -e "${RED}✗ Docker config file not found${NC}"
    echo -e "${YELLOW}ℹ️  Run 'docker login' first${NC}"
    exit 1
fi
echo -e "${GREEN}✓ Docker config file exists${NC}"
echo ""

# Check 2: Credentials or credential store
echo -e "${YELLOW}▶ Checking Docker Hub credentials...${NC}"

HAS_AUTHS=false
HAS_CRED_STORE=false
HAS_DOCKER_IO=false

# Check for auths section
if grep -q "auths" "${HOME}/.docker/config.json" 2>/dev/null; then
    HAS_AUTHS=true
    echo -e "${GREEN}✓ Auth configuration found${NC}"

    # Check for Docker Hub specifically
    if grep -q "https://index.docker.io/v1/\|docker.io" "${HOME}/.docker/config.json" 2>/dev/null; then
        HAS_DOCKER_IO=true
        echo -e "${GREEN}✓ Docker Hub credentials configured${NC}"
    fi
fi

# Check for credential store
if grep -q "credsStore\|credStore" "${HOME}/.docker/config.json" 2>/dev/null; then
    HAS_CRED_STORE=true
    CRED_STORE=$(grep -o '"credsStore"[[:space:]]*:[[:space:]]*"[^"]*"' "${HOME}/.docker/config.json" | cut -d'"' -f4)
    echo -e "${GREEN}✓ Credential helper configured: ${CRED_STORE}${NC}"
fi

echo ""

# Check 3: Test Docker Hub access
echo -e "${YELLOW}▶ Testing Docker Hub access...${NC}"
if docker pull hello-world:latest > /dev/null 2>&1; then
    docker rmi hello-world:latest > /dev/null 2>&1
    echo -e "${GREEN}✓ Successfully pulled test image from Docker Hub${NC}"
    echo -e "${GREEN}✓ Docker Hub access confirmed${NC}"
    ACCESS_OK=true
else
    echo -e "${RED}✗ Failed to pull test image from Docker Hub${NC}"
    ACCESS_OK=false
fi

echo ""
echo "─────────────────────────────────────────────────────────────"
echo ""

# Summary
if $HAS_DOCKER_IO || $HAS_CRED_STORE; then
    if $ACCESS_OK; then
        echo -e "${GREEN}✅ Docker Hub Login Status: VERIFIED${NC}"
        echo ""
        echo "You are logged into Docker Hub and can push images."
        echo ""

        # Try to show username if possible
        if [ -f "${HOME}/.docker/config.json" ]; then
            # Try to extract username from config (may not always be present)
            USERNAME=$(jq -r '.auths."https://index.docker.io/v1/".username // empty' "${HOME}/.docker/config.json" 2>/dev/null)
            if [ -n "$USERNAME" ]; then
                echo "Logged in as: ${USERNAME}"
            fi
        fi
    else
        echo -e "${YELLOW}⚠️  Docker Hub Login Status: UNCERTAIN${NC}"
        echo ""
        echo "Credentials are configured but access test failed."
        echo "This might be due to network issues."
        echo ""
        echo "Try:"
        echo "  docker login"
    fi
else
    echo -e "${RED}❌ Docker Hub Login Status: NOT LOGGED IN${NC}"
    echo ""
    echo "To log in to Docker Hub, run:"
    echo "  docker login"
    echo ""
    echo "Then enter your Docker Hub username and password when prompted."
fi

echo ""
echo "─────────────────────────────────────────────────────────────"
echo ""

# Show config snippet
read -p "Show Docker config details? (y/N) " -n 1 -r
echo
if [[ $REPLY =~ ^[Yy]$ ]]; then
    echo ""
    echo -e "${YELLOW}Docker Config (~/.docker/config.json):${NC}"
    if command -v jq > /dev/null 2>&1; then
        # Pretty print with jq if available
        cat "${HOME}/.docker/config.json" | jq '.'
    else
        # Show raw JSON
        cat "${HOME}/.docker/config.json"
    fi
fi

echo ""
