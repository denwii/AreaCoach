//go:build linux

package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/moxcomic/go-webview"
	_ "github.com/moxcomic/go-webview/embedded"

	"areacoach/internal/platform"
)

const windowTitle = "Area Coach"

func acquireSingleInstance() bool { return true }

func showUI(url, _, _ string) {
	wv, err := webview.New(false)
	if err != nil {
		log.Printf("can't create the desktop window: %v; opening the browser instead", err)
		if err := platform.Open(url); err != nil {
			platform.MessageBox(windowTitle, "I can't open the desktop window or the browser:\n"+err.Error(), true)
			return
		}
		fmt.Println("Area Coach is open in the browser. Keep this terminal open; press Ctrl+C to quit.")
		waitForQuit()
		return
	}
	defer wv.Destroy()

	sw, sh := platform.ScreenSize()
	w, h := 1180, 820
	if sw > 0 && w > sw*92/100 {
		w = sw * 92 / 100
	}
	if sh > 0 && h > sh*90/100 {
		h = sh * 90 / 100
	}
	wv.SetTitle(windowTitle)
	wv.SetSize(w, h, webview.HintNone)
	wv.Navigate(url)
	wv.Run()
}

func waitForQuit() {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	<-c
}
