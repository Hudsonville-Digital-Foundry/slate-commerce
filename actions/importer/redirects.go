package importer

import (
	"context"
	"errors"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/redirects"
)

func (j *job) redirects(ctx context.Context, rows []row) error {
	for _, column := range []string{"redirect from", "redirect to"} {
		if err := require(rows, column); err != nil {
			return err
		}
	}

	for _, r := range rows {
		created, err := redirects.Put(ctx, redirects.Rule{From: r.get("redirect from"), To: r.get("redirect to")})

		if problem, ok := errors.AsType[*redirects.Problem](err); ok {
			j.Skipped++
			j.problem(r, "%s", problem.Message)
		} else if err != nil {
			return err
		} else {
			j.count(created)
		}
	}

	return nil
}
