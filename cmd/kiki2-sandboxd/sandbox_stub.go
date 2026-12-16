//go:build !linux

package main

import (
	"errors"
	"io"
)

type sandboxCmd struct {
	Workspace string
	UID, GID  int
	Args      []string
}

func (c *sandboxCmd) start() (io.ReadCloser, io.WriteCloser, <-chan int, error) {
	return nil, nil, nil, errors.New("sandbox only supported on linux")
}
func (c *sandboxCmd) kill() error             { return nil }
func (c *sandboxCmd) waitCode(<-chan int) int { return 1 }
func runStage2([]string)                      {}
