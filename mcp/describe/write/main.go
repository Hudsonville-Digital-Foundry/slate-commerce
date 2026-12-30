// Command write keeps what every address of the admin takes in mcp/inputs.json.
// Run it with go generate ./mcp after a change to a form or a route.
package main

import (
	"log"
	"os"

	"github.com/hudsonville-digital-foundry/slate-commerce/mcp/describe"
)

func main() {
	contents, err := describe.Encode("..")
	if err != nil {
		log.Fatal(err)
	}

	if err := os.WriteFile("inputs.json", contents, 0o644); err != nil {
		log.Fatal(err)
	}
}
