//go:build !windows

package main

import (
	"errors"
	"fmt"
	"io"
)

// Stand-in so the app can be tested on other systems. RoGrind is Windows only.
type device struct{}

func (device) Key(uint16, bool)                         {}
func (device) Button(int, bool, bool, float64, float64) {}
func (device) Move(float64, float64)                    {}
func (device) Turn(int, int)                            {}
func (device) Scroll(int)                               {}
func (device) RobloxFocused() bool                      { return true }
func robloxRunning() bool                               { return true }
func notify(t, s string)                                { fmt.Println("notify:", t, s) }
func recordHooks(bool)                                  {}
func robloxReady() bool                                 { return true }
func miniWindow(bool, bool, bool)                       {}
func discordOpen(int) (io.ReadWriteCloser, error)       { return nil, errors.New("no") }
func panicKey(bool)                                     {}
func toggleWindow(string, bool)                         {}
func showWindow(string, bool)                           {}
func pinWindow(bool)                                    {}
func openRoblox(int64)                                  {}
func quitApp()                                          {}
func fatal(s string)                                    { fmt.Println(s) }
func runPlatform(a *app)                                { fmt.Println(a.url()); select {} }

func openLink(u string)               { fmt.Println("open:", u) }
func seal(b []byte) ([]byte, error)   { return b, nil }
func unseal(b []byte) ([]byte, error) { return b, nil }
func setup() bool                     { return false }
func isInstalled() bool               { return false }
func startupOn() bool                 { return false }
func setStartup(bool) error           { return nil }
func restart(string) error            { return nil }
