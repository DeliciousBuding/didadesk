//go:build !windows

package ui

import "github.com/egoist/mygo"

func configureNativeFrame(*mygo.Window) {}

func updateNativeFrame(*mygo.Window) {}
