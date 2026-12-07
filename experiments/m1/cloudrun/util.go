package main

import (
	"context"
	"io"
	"net"
	"runtime"

	"google.golang.org/api/iterator"
)

type (
	readCloser = io.ReadCloser
	reader     = io.Reader
	listener   = net.Listener
)

var errIteratorDone = iterator.Done

func goroutines() int { return runtime.NumGoroutine() }

var _ = context.Background
