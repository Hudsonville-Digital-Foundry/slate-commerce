package commands

import (
	"context"
	"os"
	"slices"
	"strconv"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/hudsonville-digital-foundry/slate-commerce/backups"
)

// RecordBackup is how deploy/slate tells about a backup that it made. It prints
// the IDs of the places that get a copy.
type RecordBackup struct{}

func (*RecordBackup) Name() string { return "backups:record" }
func (*RecordBackup) Description() string {
	return "Note a backup that the server made, and list where copies go. ./slate backup does this"
}

func (*RecordBackup) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "name", Description: "The name of the file", Required: true},
		{Name: "size", Description: "Its size in bytes", Required: true},
		{Name: "others", Description: "The names of all backups on the server, with commas between them"},
	}
}

func (*RecordBackup) Run(ctx context.Context, c *console.Console) error {
	size, err := strconv.ParseInt(c.Args[1], 10, 64)
	if err != nil {
		return console.Usagef("%s isn't a size in bytes", c.Args[1])
	}

	names := []string{}
	for _, others := range c.Args[2:] {
		names = slices.AppendSeq(names, strings.SplitSeq(others, ","))
	}

	places, err := backups.Record(ctx, c.Args[0], size, names)
	for _, id := range places {
		c.Linef("%d", id)
	}

	return err
}

// CopyBackup reads the file from its input, because the server's files belong to
// someone else.
type CopyBackup struct{}

func (*CopyBackup) Name() string { return "backups:copy" }
func (*CopyBackup) Description() string {
	return "Copy a backup to one of its other places. ./slate backup does this"
}

func (*CopyBackup) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "name", Description: "The name of the file, which comes in through the input", Required: true},
		{Name: "place", Description: "The ID of the place", Required: true},
	}
}

func (*CopyBackup) Run(ctx context.Context, c *console.Console) error {
	place, err := strconv.ParseInt(c.Args[1], 10, 64)
	if err != nil {
		return console.Usagef("%s isn't the ID of a place", c.Args[1])
	}

	return backups.Copy(ctx, c.Args[0], place, os.Stdin)
}

// OpenBackup is how deploy/slate restores an encrypted copy.
type OpenBackup struct{}

func (*OpenBackup) Name() string { return "backups:open" }
func (*OpenBackup) Description() string {
	return "Decrypt a copy of a backup, from the input to the output. ./slate restore does this"
}

func (*OpenBackup) Run(ctx context.Context, c *console.Console) error {
	return backups.Open(os.Stdout, os.Stdin)
}
