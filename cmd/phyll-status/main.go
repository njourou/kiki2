// phyll-status prints Phyll Composio + catalogue wiring (read-only; no posts).
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/njourou/kiki2/internal/phyll"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	c := phyll.NewFromEnv()
	out, err := c.ConnectionStatus(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(out)
	prod, err := c.ListProducts(ctx, "duvet", "", 3)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(prod)
	_ = os.Stdout
}
