//go:build android && cgo

package main

import (
	"github.com/Maxiviper117/voa/android"
	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/internal/platform/androiddemo"
)

func init() {
	if err := android.Register(func() app.Program[androiddemo.Model, androiddemo.Message] {
		return androiddemo.Program(nil)
	}); err != nil {
		panic(err)
	}
}

func main() {}
