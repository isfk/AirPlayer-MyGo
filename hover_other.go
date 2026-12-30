//go:build !darwin

package main

func (a *app) setupNative() {}

func (a *app) applyNativeBlur(v float64) {}
