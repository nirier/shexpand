#!/usr/bin/env bash
source config/common.sh
. config/gcc.sh

TARGET="gcc${GCC_VERSION}"
OUTPUT="${BUILD_ROOT}/${TARGET}"
VERSION=$(git describe --tags)
ARTIFACT="$OUTPUT/${VERSION}"
echo "$ARTIFACT"
