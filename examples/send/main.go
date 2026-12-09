// Command send sends one WhatsApp text and waits for it to be delivered.
//
//	TOUTYE_API_KEY=... TOUTYE_TO=+2250700000000 go run ./examples/send
//
// TOUTYE_BASE_URL picks the API (https://api.staging.toutye.com for staging); TOUTYE_TEXT the words.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/toutye/toutye-go"
)

func main() {
	var opts []toutye.Option
	if u := os.Getenv("TOUTYE_BASE_URL"); u != "" {
		opts = append(opts, toutye.WithBaseURL(u))
	}
	client, err := toutye.NewClient("", opts...)
	if err != nil {
		log.Fatal(err)
	}
	to := os.Getenv("TOUTYE_TO")
	if to == "" {
		log.Fatal("set TOUTYE_TO to the recipient's phone, like +2250700000000")
	}
	text := os.Getenv("TOUTYE_TEXT")
	if text == "" {
		text = "toutye-go " + toutye.Version + " check"
	}
	ctx := context.Background()

	msg, err := client.Messages.Send(ctx, &toutye.MessageSendParams{
		To:   toutye.String(to),
		Type: "text",
		Text: &toutye.TextContent{Body: text},
	})
	if err != nil {
		var e *toutye.Error
		if errors.As(err, &e) {
			log.Fatalf("refused: %d %s: %s (field %q)", e.StatusCode, e.Code, e.Message, e.Field)
		}
		log.Fatal(err)
	}
	fmt.Printf("sent %s: %s\n", msg.ID, msg.Status)

	deadline := time.Now().Add(120 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(3 * time.Second)
		msg, err = client.Messages.Get(ctx, msg.ID)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("  %s\n", msg.Status)
		switch msg.Status {
		case "delivered", "read":
			fmt.Printf("final %s: %s\n", msg.ID, msg.Status)
			return
		case "failed":
			reason := ""
			if msg.Error != nil {
				reason = msg.Error.Code
			}
			log.Fatalf("final %s: failed %s", msg.ID, reason)
		}
	}
	log.Fatalf("final %s: still %s after 120 s", msg.ID, msg.Status)
}
