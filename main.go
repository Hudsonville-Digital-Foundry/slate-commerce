package main

import (
	laravel "go.laravel.com"

	"github.com/hudsonville-digital-foundry/slate-commerce/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options())
}
