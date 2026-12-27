declare -A FLAGS=([debug]=-g [release]=-O2)
ARGS=(gcc "hello world.c" "${FLAGS[release]}")
echo "${ARGS[@]}"
