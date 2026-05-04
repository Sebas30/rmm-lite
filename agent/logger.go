package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
)

// setupLogger configura logs a archivo + stderr
func setupLogger() (*os.File, error) {
	dir := os.Getenv("ProgramData")
	if dir == "" {
		dir = "C:\\ProgramData"
	}
	logDir := filepath.Join(dir, "RMMAgent")
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return nil, err
	}

	logFile := filepath.Join(logDir, "agent.log")
	f, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return nil, err
	}

	// Escribir tanto a archivo como a stderr (cuando se ejecuta manualmente)
	mw := io.MultiWriter(os.Stderr, f)
	log.SetOutput(mw)
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	return f, nil
}
