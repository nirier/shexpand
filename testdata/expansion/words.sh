BASE=compiler
echo "${BASE^^}" file{01..05}.cpp "$((7 * 6))"
cat <<TEXT
Hello $BASE
TEXT
