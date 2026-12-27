touch /tmp/shexpand-should-not-exist
echo dangerous
$(touch /tmp/shexpand-command-substitution)
`touch /tmp/shexpand-backtick`
> /tmp/shexpand-output
cat <(touch /tmp/shexpand-input) >(touch /tmp/shexpand-process)
eval 'touch /tmp/shexpand-eval'
trap 'touch /tmp/shexpand-trap' EXIT
if touch /tmp/shexpand-condition; then touch /tmp/shexpand-body; fi
f() { touch /tmp/shexpand-function; }
f
source <(touch /tmp/shexpand-dynamic)
x=$((a[$(touch /tmp/shexpand-arithmetic)]))
cat <<EOF
$(touch /tmp/shexpand-heredoc)
EOF
