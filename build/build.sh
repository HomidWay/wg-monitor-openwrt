#!/bin/sh
set -e

VERSION="1.0-1"
PKG_NAME="wg-monitor"
SOURCE_DIR=".."

# Detect architecture
UNAME_ARCH=$(uname -m)
case "$UNAME_ARCH" in
    x86_64)         GOARCH="amd64";  OPENWRT_ARCH="x86_64" ;;
    i386|i686)      GOARCH="386";    OPENWRT_ARCH="x86" ;;
    aarch64)        GOARCH="arm64";  OPENWRT_ARCH="aarch64" ;;
    armv7l)         GOARCH="arm";    OPENWRT_ARCH="arm-v7" ;;
    armv6l)         GOARCH="arm";    OPENWRT_ARCH="arm-v6" ;;
    mips)           GOARCH="mips";   OPENWRT_ARCH="mips" ;;
    mipsle|mipsel)  GOARCH="mipsle"; OPENWRT_ARCH="mipsel" ;;
    *)
        echo "Unsupported architecture: $UNAME_ARCH"
        exit 1
    ;;
esac

echo "Detected architecture: $UNAME_ARCH -> Go: $GOARCH, OpenWrt: $OPENWRT_ARCH"

echo "Building binary..."
cd "$SOURCE_DIR"
GOOS=linux GOARCH=$GOARCH go build -ldflags="-s -w" -o "build/wg-monitor" .
cd "build"

echo "Creating package structure..."
mkdir -p ipk/control
mkdir -p ipk/data/usr/sbin
mkdir -p ipk/data/etc/init.d

cat > ipk/control/control << EOF
Package: $PKG_NAME
Version: $VERSION
Architecture: $OPENWRT_ARCH
Maintainer: HomidWay
Description: WireGuard/AmneziaWG interface monitor
EOF

cp wg-monitor ipk/data/usr/sbin/wg-monitor
cp init.d/wg-monitor ipk/data/etc/init.d/wg-monitor
cp control/postinst ipk/control/postinst
cp control/prerm ipk/control/prerm
chmod +x ipk/data/usr/sbin/wg-monitor
chmod +x ipk/data/etc/init.d/wg-monitor
chmod +x ipk/control/postinst
chmod +x ipk/control/prerm

echo "Building ipk..."
echo "2.0" > ipk/debian-binary
tar -czf ipk/control.tar.gz -C ipk/control .
tar -czf ipk/data.tar.gz -C ipk/data .

cd ipk
tar -czf "../${PKG_NAME}_${VERSION}_${OPENWRT_ARCH}.ipk" ./debian-binary ./control.tar.gz ./data.tar.gz
cd ..

rm -rf ipk wg-monitor

echo "Done: ${PKG_NAME}_${VERSION}_${OPENWRT_ARCH}.ipk"