package main

import (
	"encoding/json"
	"fmt"
	"log"
	"log/slog"

	"github.com/gordonklaus/portaudio"
	"github.com/gorilla/websocket"
)

type Result struct {
	Text string `json:"text"`
}

type Partial struct {
	Partial string `json:"partial"`
}

func main() {
	ws, _, err := websocket.DefaultDialer.Dial("ws://localhost:2700", nil)
	if err != nil {
		log.Fatal("dial:", err)
	}
	defer func(ws *websocket.Conn) {
		err = ws.Close()
		if err != nil {
			slog.Error("defer ws close", slog.Any("value", err))
		}
	}(ws)

	err = portaudio.Initialize()
	if err != nil {
		return
	}
	defer func() {
		err = portaudio.Terminate()
		if err != nil {
			slog.Error("defer portaudio Terminate", slog.Any("value", err))
		}
	}()

	const inputRate = 44100
	const targetRate = 16000
	in := make([]float32, 4096)
	stream, err := portaudio.OpenDefaultStream(1, 0, float64(inputRate), len(in), in)
	if err != nil {
		panic(err)
	}
	defer func(stream *portaudio.Stream) {
		err = stream.Close()
		if err != nil {
			slog.Error("defer stream close", slog.Any("value", err))
		}
	}(stream)

	err = stream.Start()
	if err != nil {
		return
	}

	defer func(stream *portaudio.Stream) {
		err = stream.Stop()
		if err != nil {
			slog.Error("defer stream stop", slog.Any("value", err))
		}
	}(stream)

	fmt.Println("Start speaking...")

	done := make(chan struct{})

	go func() {
		defer close(done)
		for {
			_, message, err := ws.ReadMessage()
			if err != nil {
				log.Println("read error:", err)
				return
			}

			var finalResult Result
			if err := json.Unmarshal(message, &finalResult); err == nil && finalResult.Text != "" {
				fmt.Printf("Final: %s  \n", finalResult.Text)

				continue
			}

			var partialResult Partial
			if err := json.Unmarshal(message, &partialResult); err == nil && partialResult.Partial != "" {
				fmt.Printf("Partial: %s\r", partialResult.Partial)
			}
		}
	}()

	for {
		select {
		case <-done:
			return
		default:
			if err := stream.Read(); err != nil {
				panic(err)
			}

			pcm := resampleToPCM16(in, inputRate, targetRate)

			if err := ws.WriteMessage(websocket.BinaryMessage, pcm); err != nil {
				log.Println("write error:", err)

				return
			}
		}
	}
}

func resampleToPCM16(input []float32, inRate, outRate int) []byte {
	outLen := len(input) * outRate / inRate
	buf := make([]byte, outLen*2)
	scale := float64(inRate) / float64(outRate)

	for i := 0; i < outLen; i++ {
		pos := float64(i) * scale
		idx := int(pos)
		frac := pos - float64(idx)

		var sample float32
		if idx+1 < len(input) {
			sample = input[idx]*float32(1-frac) + input[idx+1]*float32(frac)
		} else {
			sample = input[len(input)-1]
		}

		if sample > 1.0 {
			sample = 1.0
		} else if sample < -1.0 {
			sample = -1.0
		}
		s := int16(sample * 32767)

		buf[i*2] = byte(s)
		buf[i*2+1] = byte(s >> 8)
	}

	return buf
}
