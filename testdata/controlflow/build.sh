if [[ "$PLATFORM" == linux ]]; then
    TARGET=linux
else
    TARGET=windows
fi
for arch in x86 arm; do
    OUTPUT="$TARGET-$arch.bin"
done
