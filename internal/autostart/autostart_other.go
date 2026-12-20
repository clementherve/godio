//go:build !windows

package autostart

import "errors"

func get() (Status, error)        { return Status{}, nil }
func set(string, bool) error      { return errors.New("starting at sign-in is only managed on Windows") }
func ensure(string) (bool, error) { return false, nil }
