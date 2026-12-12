//go:build !desktop

package main

import (
	"context"
	"net"
)

func launch(ctx context.Context, addr, dir string, auto bool) error {
	l, e := net.Listen("tcp", addr)
	if e != nil {
		return e
	}
	defer l.Close()
	s, e := openStore(dir)
	if e != nil {
		return e
	}
	defer s.db.Close()
	if e = s.seed(); e != nil {
		return e
	}
	return serve(ctx, s, l, auto)
}
