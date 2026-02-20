#!/bin/bash
set -euo pipefail

IMAGE_NAME="${1:-ubuntu-base}"
IMAGE_VERSION="${2:-1.0}"
SIZE_MB="${3:-512}"
OUTPUT_DIR="/var/lib/microvm/images/${IMAGE_NAME}-${IMAGE_VERSION}"

echo "=== Creating rootfs: ${IMAGE_NAME}-${IMAGE_VERSION} (${SIZE_MB}MB) ==="

if [ "$(id -u)" -ne 0 ]; then
    echo "ERROR: This script must be run as root"
    exit 1
fi

mkdir -p "${OUTPUT_DIR}"
ROOTFS="${OUTPUT_DIR}/rootfs.ext4"

echo "[1/4] Creating ext4 image..."
dd if=/dev/zero of="${ROOTFS}" bs=1M count="${SIZE_MB}" status=progress
mkfs.ext4 "${ROOTFS}"

echo "[2/4] Mounting and populating..."
MOUNT_DIR=$(mktemp -d)
mount "${ROOTFS}" "${MOUNT_DIR}"

if command -v debootstrap &> /dev/null; then
    debootstrap --include=openssh-server,curl,wget,iproute2,iputils-ping,dnsutils,net-tools \
        jammy "${MOUNT_DIR}" http://archive.ubuntu.com/ubuntu
else
    echo "  debootstrap not found, creating minimal rootfs..."
    mkdir -p "${MOUNT_DIR}"/{bin,sbin,etc,proc,sys,usr/{bin,sbin},dev,tmp,var/log,run,root}

    if command -v busybox &> /dev/null; then
        cp "$(which busybox)" "${MOUNT_DIR}/bin/busybox"
        chroot "${MOUNT_DIR}" /bin/busybox --install -s /bin
    fi
fi

echo "[3/4] Configuring..."
echo "microvm" > "${MOUNT_DIR}/etc/hostname"

cat > "${MOUNT_DIR}/etc/network/interfaces" 2>/dev/null <<EOF || true
auto lo
iface lo inet loopback

auto eth0
iface eth0 inet dhcp
EOF

cat > "${MOUNT_DIR}/etc/resolv.conf" <<EOF
nameserver 8.8.8.8
nameserver 8.8.4.4
EOF

echo "[4/4] Cleaning up..."
umount "${MOUNT_DIR}"
rmdir "${MOUNT_DIR}"

cat > "${OUTPUT_DIR}/metadata.json" <<EOF
{
  "id": "${IMAGE_NAME}-${IMAGE_VERSION}",
  "name": "${IMAGE_NAME}",
  "version": "${IMAGE_VERSION}",
  "kernel_path": "/var/lib/microvm/kernels/vmlinux",
  "rootfs_path": "${ROOTFS}",
  "size_bytes": $(stat -c %s "${ROOTFS}"),
  "created_at": "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
}
EOF

echo ""
echo "=== rootfs created ==="
echo "  Image ID: ${IMAGE_NAME}-${IMAGE_VERSION}"
echo "  Path: ${ROOTFS}"
echo "  Size: ${SIZE_MB}MB"
