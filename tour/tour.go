// Package tour remembers how far each member of staff is in the tour of the
// admin. The lessons themselves, and the made-up store that people practice in,
// only exist in their browser: resources/js/lib/practice.
package tour

import (
	"context"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/whatsnew"
)

// later is set in a session where someone skipped the welcome or the news, so
// that it comes back the next time they sign in.
const later = "tour.later"

// State is what the admin needs to know about someone's tour.
type State struct {
	// Welcome says that they never saw the welcome.
	Welcome bool `json:"welcome"`
	// Later says that they skipped the welcome or the news for now.
	Later bool `json:"later"`
	// Done are the lessons that they finished.
	Done []string `json:"done"`
	// Current is the lesson that they are in, or empty.
	Current string `json:"current"`
}

func Of(r *web.Request, user models.User) State {
	skipped, _ := r.Session().Value[bool](later)
	state := State{Welcome: user.Tour == nil, Later: skipped, Done: []string{}}

	if user.Tour != nil {
		state.Current = user.Tour.V.Current
		state.Done = append(state.Done, user.Tour.V.Done...)
	}

	return state
}

// Skip puts the welcome or the news off until someone signs in again.
func Skip(r *web.Request) { r.Session().Put(later, true) }

// Dismiss closes the welcome, and the news up to a version, for good.
func Dismiss(ctx context.Context, user *models.User, version string) error {
	return change(ctx, user, version, func(*models.Tour) {})
}

// Start remembers which lesson someone is in, so that they can go on later.
func Start(ctx context.Context, user *models.User, version, lesson string) error {
	return change(ctx, user, version, func(t *models.Tour) { t.Current = lesson })
}

func Finish(ctx context.Context, user *models.User, lesson string) error {
	return change(ctx, user, "", func(t *models.Tour) {
		if !slices.Contains(t.Done, lesson) {
			t.Done = append(t.Done, lesson)
		}
		t.Current = ""
	})
}

func change(ctx context.Context, user *models.User, version string, edit func(*models.Tour)) error {
	var now models.Tour
	if user.Tour != nil {
		now = user.Tour.V
	}
	edit(&now)

	if err := model.Update(ctx, user, db.Values{"tour": db.JSON[models.Tour]{V: now}}); err != nil {
		return err
	}

	return whatsnew.Seen(ctx, user, version)
}

// Lesson is what the ID of a lesson looks like. The browser knows which ones
// there are.
const Lesson = `^[a-z][a-z-]{0,39}$`
