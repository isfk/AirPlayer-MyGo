//go:build !darwin && !windows

package main

func (a *app) setupNative() {}

func (a *app) applyNativeBlur(v float64) {}
