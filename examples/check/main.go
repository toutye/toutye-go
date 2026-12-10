// Command check reads the account, its numbers, recent messages and a price, and shows an error.
//
//	TOUTYE_API_KEY=... TOUTYE_TO=+2250700000000 go run ./examples/check
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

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
	ctx := context.Background()

	acct, err := client.Account.Get(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("account: %s (%s, %s key, %s)\n", acct.Name, acct.Offer, acct.KeyMode, acct.Currency)

	nums, err := client.Numbers.List(ctx)
	if err != nil {
		log.Fatal(err)
	}
	for _, n := range nums.Data {
		fmt.Printf("number: %s %s %s\n", n.ID, n.Phone, n.Status)
	}

	first, err := client.Messages.List(ctx, &toutye.MessageListParams{Limit: toutye.Int(2)})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("first page: %d messages, hasMore %v\n", len(first.Data), first.HasMore)

	// Pages of 2, so the walk crosses pages; stop after 5 messages.
	count := 0
	for m, err := range client.Messages.ListAutoPaging(ctx, &toutye.MessageListParams{Limit: toutye.Int(2)}) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("message: %s %s %s %s\n", m.ID, m.CreatedAt.Format("2006-01-02T15:04:05.000Z07:00"), m.Direction, m.Status)
		if count++; count == 5 {
			break
		}
	}

	if to := os.Getenv("TOUTYE_TO"); to != "" {
		q, err := client.Pricing.Quote(ctx, &toutye.PriceQuoteParams{To: to, Category: "service"})
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("price: %d micros %s (free %v)\n", q.PriceMicros, q.Currency, q.Free)
	}

	_, err = client.Messages.Get(ctx, "msg_does_not_exist")
	var e *toutye.Error
	if errors.As(err, &e) {
		fmt.Printf("error: kind=%s status=%d code=%s message=%q request=%s notFound=%v\n", e.Kind, e.StatusCode, e.Code, e.Message, e.RequestID, toutye.IsNotFound(err))
	} else {
		log.Fatalf("expected a not-found error, got %v", err)
	}
}
