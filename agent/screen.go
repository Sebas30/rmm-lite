package main

import (
	"bytes"
	"image/jpeg"
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kbinani/screenshot"
)

// ScreenStreamer maneja el streaming de pantalla de este agente
type ScreenStreamer struct {
	conn      *websocket.Conn
	writeMu   *sync.Mutex // mutex compartido con el resto del código que escribe al WS
	mu        sync.Mutex
	streaming bool
	stopCh    chan struct{}
	quality   int // 1-100, calidad JPEG
	fps       int // frames por segundo
}

func NewScreenStreamer(conn *websocket.Conn, writeMu *sync.Mutex) *ScreenStreamer {
	return &ScreenStreamer{
		conn:    conn,
		writeMu: writeMu,
		quality: 60,
		fps:     7,
	}
}

func (s *ScreenStreamer) Start() {
	s.mu.Lock()
	if s.streaming {
		s.mu.Unlock()
		return
	}
	s.streaming = true
	s.stopCh = make(chan struct{})
	s.mu.Unlock()

	log.Println("Streaming de pantalla: INICIADO")
	go s.loop()
}

func (s *ScreenStreamer) Stop() {
	s.mu.Lock()
	if !s.streaming {
		s.mu.Unlock()
		return
	}
	s.streaming = false
	close(s.stopCh)
	s.mu.Unlock()
	log.Println("Streaming de pantalla: DETENIDO")
}

func (s *ScreenStreamer) loop() {
	interval := time.Duration(1000/s.fps) * time.Millisecond
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			if err := s.captureAndSend(); err != nil {
				log.Printf("Error capturando pantalla: %v", err)
				// No salimos del loop, intentamos en el siguiente tick
			}
		}
	}
}

func (s *ScreenStreamer) captureAndSend() error {
	// Capturar el monitor principal (índice 0)
	n := screenshot.NumActiveDisplays()
	if n == 0 {
		return nil
	}

	bounds := screenshot.GetDisplayBounds(0)
	img, err := screenshot.CaptureRect(bounds)
	if err != nil {
		return err
	}

	// Comprimir a JPEG
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: s.quality}); err != nil {
		return err
	}

	// Enviar como mensaje binario.
	// Prefijamos con un byte 0x01 para identificar que es un frame de pantalla.
	// (Los demás mensajes son JSON de texto, así diferenciamos en el servidor.)
	data := append([]byte{0x01}, buf.Bytes()...)

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.conn.WriteMessage(websocket.BinaryMessage, data)
}