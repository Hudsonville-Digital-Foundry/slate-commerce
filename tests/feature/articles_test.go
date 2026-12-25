package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/articles"
	"github.com/hudsonville-digital-foundry/slate-commerce/database/factories"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func TestGuidesKeepWhatEachPersonWrote(t *testing.T) {
	client := tests.New(t)
	ada, bo := client.Create(factories.User), client.Create(factories.User)
	guide := models.Article{Kind: models.ArticleGuide}

	write := func(user *models.User, title string) {
		t.Helper()
		must(t, articles.Save(client.ActingAs(user).Context(), &guide, articles.Text{Title: title, Body: "<p>Open it.</p><script>x</script>"}))
	}

	write(&ada, "Joy-Con drift")
	write(&ada, "Joy-Con stick drift")
	write(&bo, "Fix Joy-Con stick drift")
	client.Travel(2 * time.Hour)
	write(&bo, "Replace a Joy-Con stick")

	history, err := articles.History(client.Context(), guide.ID)
	must(t, err)
	if len(history) != 3 || history[0].Title != "Replace a Joy-Con stick" || history[2].Title != "Joy-Con stick drift" || history[2].User.ID != ada.ID {
		t.Fatalf("the history is %+v", history)
	}

	current, err := articles.Current(client.Context(), guide)
	must(t, err)
	if current.ID != history[0].ID || current.Body != "<p>Open it.</p>" {
		t.Errorf("staff see %+v", current)
	}

	kept, err := model.Find[models.Article](client.Context(), guide.ID)
	must(t, err)
	if kept.PublishedRevisionID != nil || kept.Handle != nil {
		t.Error("a guide became public by itself")
	}
}
