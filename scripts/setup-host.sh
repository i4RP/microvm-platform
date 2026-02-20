#!/bin/bash
set -euo pipefail

echo "=== microvm-platform Host Setup ==="

if [ "$(id -u)" -ne 0 ]; then
    echo "ERROR: This script must be run as root"
    exit 1
fi

FIRECRACKER_VERSION="v1.7.0"
ARCH=$(uname -m)

echo "[1/6] Checking KVM support..."
if [ ! -e /dev/kvm ]; then
    echo "ERROR: /dev/kvm not found. KVM is required for Firecracker."
    echo "  - On AWS: Use bare metal instances (*.metal) or C8i/M8i/R8i with nested virtualization"
    echo "  - On Hetzner: Bare metal servers have KVM by default"
    exit 1
fi
echo "  KVM is available"

echo "[2/6] Installing Firecracker ${FIRECRACKER_VERSION}..."
if [ ! -f /usr/local/bin/firecracker ]; then
    RELEASE_URL="https://github.com/firecracker-microvm/firecracker/releases/download/${FIRECRACKER_VERSION}"
    curl -sSL "${RELEASE_URL}/firecracker-${FIRECRACKER_VERSION}-${ARCH}.tgz" -o /tmp/firecracker.tgz
    tar -xzf /tmp/firecracker.tgz -C /tmp
    mv /tmp/release-${FIRECRACKER_VERSION}-${ARCH}/firecracker-${FIRECRACKER_VERSION}-${ARCH} /usr/local/bin/firecracker
    mv /tmp/release-${FIRECRACKER_VERSION}-${ARCH}/jailer-${FIRECRACKER_VERSION}-${ARCH} /usr/local/bin/jailer
    chmod +x /usr/local/bin/firecracker /usr/local/bin/jailer
    rm -rf /tmp/firecracker.tgz /tmp/release-${FIRECRACKER_VERSION}-${ARCH}
    echo "  Firecracker installed"
else
    echo "  Firecracker already installed"
fi

echo "[3/6] Creating directories..."
mkdir -p /var/lib/microvm/kernels
mkdir -p /var/lib/microvm/images
mkdir -p /var/lib/microvm/overlays
mkdir -p /tmp/microvm/sockets
mkdir -p /srv/jailer
mkdir -p /etc/cni/conf.d
mkdir -p /opt/cni/bin
echo "  Directories created"

echo "[4/6] Downloading sample kernel..."
KERNEL_URL="https://s3.amazonaws.com/spec.ccfc.min/img/quickstart_guide/${ARCH}/kernels/vmlinux-5.10.217"
if [ ! -f /var/lib/microvm/kernels/vmlinux ]; then
    curl -sSL "${KERNEL_URL}" -o /var/lib/microvm/kernels/vmlinux
    echo "  Kernel downloaded"
else
    echo "  Kernel already exists"
fi

echo "[5/6] Enabling IP forwarding..."
sysctl -w net.ipv4.ip_forward=1
echo "net.ipv4.ip_forward=1" > /etc/sysctl.d/99-microvm.conf
echo "  IP forwarding enabled"

echo "[6/6] Installing CNI plugins..."
if [ ! -f /opt/cni/bin/bridge ]; then
    CNI_VERSION="v1.4.0"
    curl -sSL "https://github.com/containernetworking/plugins/releases/download/${CNI_VERSION}/cni-plugins-linux-${ARCH}-${CNI_VERSION}.tgz" -o /tmp/cni-plugins.tgz
    tar -xzf /tmp/cni-plugins.tgz -C /opt/cni/bin
    rm /tmp/cni-plugins.tgz
    echo "  CNI plugins installed"
else
    echo "  CNI plugins already installed"
fi

echo ""
echo "=== Setup Complete ==="
echo "Next steps:"
echo "  1. Build the platform: make build"
echo "  2. Start the API server: ./bin/apiserver --config configs/apiserver.json"
echo "  3. Start a node agent:   ./bin/nodeagent --config configs/nodeagent.json"
echo "  4. Use the CLI:          ./bin/vmctl health"
