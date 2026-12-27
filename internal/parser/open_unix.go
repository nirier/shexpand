//go:build unix

package parser

import "syscall"

const nonblock = syscall.O_NONBLOCK
