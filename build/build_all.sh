#!/bin/sh
set -e

VERSION="1.0-1"
PKG_NAME="wg-monitor"
SOURCE_DIR=".."
OUT_DIR="./dist"

mkdir -p "$OUT_DIR"

# Format: "GOARCH|GOARM|GOMIPS|OPENWRT_ARCH|LABEL"
TARGETS="
amd64|||x86_64|x86_64
arm64|||aarch64_cortex-a53|aarch64_cortex-a53
arm64|||aarch64_generic|aarch64_generic
arm|7||arm_cortex-a7_neon-vfpv4|arm_cortex-a7
arm|7||arm_cortex-a9|arm_cortex-a9
arm|7||arm_cortex-a15_neon-vfpv4|arm_cortex-a15
arm|5||arm_arm926ej-s|arm_arm926ej-s
386|||i386_pentium4|i386_pentium4
mips||hardfloat|mips_24kc|mips_24kc
mipsle||softfloat|mipsel_24kc|mipsel_24kc
mipsle||softfloat|mipsel_mips32|mipsel_mips32
"

build_target() {
    GOARCH=$1
    GOARM=$2
    GOMIPS=$3
    OPENWRT_ARCH=$4
    LABEL=$5

    echo ""
    echo "==> Building for $LABEL (GOARCH=$GOARCH GOARM=$GOARM GOMIPS=$GOMIPS)..."

    # Build binary
    cd "$SOURCE_DIR"
    GOOS=linux GOARCH=$GOARCH GOARM=$GOARM GOMIPS=$GOMIPS \
        go build -ldflags="-s -w" -o "build/tmp_binary" .
    cd "build"

    # Create ipk structure
    mkdir -p ipk/control
    mkdir -p ipk/data/usr/sbin
    mkdir -p ipk/data/etc/init.d

    cat > ipk/control/control << EOF
Package: $PKG_NAME
Version: $VERSION
Architecture: $OPENWRT_ARCH
Maintainer: YourName
Description: WireGuard interface monitor
EOF

    cp control/postinst ipk/control/postinst
    cp control/prerm ipk/control/prerm
    chmod +x ipk/control/postinst
    chmod +x ipk/control/prerm

    cp tmp_binary ipk/data/usr/sbin/wg-monitor
    cp init.d/wg-monitor ipk/data/etc/init.d/wg-monitor
    chmod +x ipk/data/usr/sbin/wg-monitor
    chmod +x ipk/data/etc/init.d/wg-monitor

    # Pack ipk
    echo "2.0" > ipk/debian-binary
    tar -czf ipk/control.tar.gz -C ipk/control .
    tar -czf ipk/data.tar.gz -C ipk/data .

    cd ipk
    tar -czf "../../build/${OUT_DIR}/${PKG_NAME}_${VERSION}_${LABEL}.ipk" \
        ./debian-binary ./control.tar.gz ./data.tar.gz
    cd ..

    # Cleanup
    rm -rf ipk tmp_binary

    echo "    Done: ${OUT_DIR}/${PKG_NAME}_${VERSION}_${LABEL}.ipk"
}

# Check Go is available
if ! command -v go > /dev/null 2>&1; then
    echo "Error: Go is not installed or not in PATH"
    exit 1
fi

echo "Building all targets..."
echo "Go version: $(go version)"

echo "$TARGETS" | while IFS='|' read -r GOARCH GOARM GOMIPS OPENWRT_ARCH LABEL; do
    # Skip empty lines
    [ -z "$GOARCH" ] && continue
    build_target "$GOARCH" "$GOARM" "$GOMIPS" "$OPENWRT_ARCH" "$LABEL"
done

echo ""
echo "All builds complete. Packages in build/dist/:"
ls -lh "$OUT_DIR"