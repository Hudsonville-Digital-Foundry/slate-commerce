package guides

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const mostMatches = 5

// Lesson is what someone learned from an earlier repair.
type Lesson struct {
	ID       int64  `json:"id"`
	Number   string `json:"number"`
	Device   string `json:"device"`
	Problem  string `json:"problem"`
	Findings string `json:"findings"`
}

// Match finds the guides about a device and what is wrong with it, best first.
func Match(ctx context.Context, device, problem string) ([]models.RepairGuide, error) {
	type row struct {
		ID     int64
		Device string
		About  string
	}
	rows, err := db.Select[row](ctx, `
		select g.id, g.device, g.fault || ' ' || r.title as about
		from repair_guides g join articles a on a.id = g.article_id join article_revisions r on r.id = a.current_revision_id
		order by g.id desc`)
	if err != nil {
		return nil, err
	}

	ids := best(rows, func(r row) (int64, int) { return r.ID, score(r.Device, r.About, device, problem) })
	found, err := model.Query[models.RepairGuide]().WhereIn("id", ids).With("article.current_revision", "parts.variant.product").Get(ctx)
	if err != nil {
		return nil, err
	}

	for _, guide := range found {
		slices.SortFunc(guide.Parts, func(a, b models.RepairGuidePart) int { return cmp.Compare(a.Position, b.Position) })
	}
	slices.SortFunc(found, func(a, b models.RepairGuide) int { return slices.Index(ids, a.ID) - slices.Index(ids, b.ID) })

	return found, nil
}

// Lessons finds what was written down after repairing similar devices, without
// the repair that someone is looking at.
func Lessons(ctx context.Context, device, problem string, except int64) ([]Lesson, error) {
	rows, err := db.Select[Lesson](ctx, `
		select id, number, device, problem, findings from repairs
		where findings <> '' and id <> ? and `+access.From(ctx).Within(0)+` order by id desc limit 2000`, except)
	if err != nil {
		return nil, err
	}

	ids := best(rows, func(l Lesson) (int64, int) { return l.ID, score(l.Device, l.Problem+" "+l.Findings, device, problem) })
	found := []Lesson{}
	for _, id := range ids {
		found = append(found, rows[slices.IndexFunc(rows, func(l Lesson) bool { return l.ID == id })])
	}

	return found, nil
}

// best returns the ids with the highest scores. Of equal ones, the first wins.
func best[T any](rows []T, rate func(T) (id int64, score int)) []int64 {
	type rated struct {
		id    int64
		score int
	}

	var all []rated
	for _, row := range rows {
		if id, score := rate(row); score > 0 {
			all = append(all, rated{id, score})
		}
	}
	slices.SortStableFunc(all, func(a, b rated) int { return cmp.Compare(b.score, a.score) })

	ids := []int64{}
	for _, r := range all[:min(len(all), mostMatches)] {
		ids = append(ids, r.id)
	}

	return ids
}

// score is zero unless one device has most of the words of the other, so that
// "Switch" is a "Nintendo Switch" and a "Nintendo DS" isn't. A guide without a
// device has to be about the problem.
func score(knownDevice, about, device, problem string) int {
	known, asked := words(knownDevice), words(device)
	same, fault := shared(known, asked), shared(words(about), words(problem))

	switch {
	case len(known) == 0:
		return fault
	case same*2 <= len(known) && same*2 <= len(asked):
		return 0
	}

	return same*3 + fault
}

func shared(a, b []string) (count int) {
	for _, word := range a {
		if slices.Contains(b, word) {
			count++
		}
	}

	return count
}

var common = []string{"the", "and", "a", "an", "it", "is", "of", "to", "in", "on", "with", "for", "no", "not", "or", "my", "was", "has", "doesn", "won", "t", "s"}

func words(text string) []string {
	found := strings.FieldsFunc(strings.ToLower(text), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) })
	slices.Sort(found)

	return slices.DeleteFunc(slices.Compact(found), func(word string) bool { return slices.Contains(common, word) })
}
