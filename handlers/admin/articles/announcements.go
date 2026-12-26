package articles

import (
	"strconv"

	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/announce"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const checkDraft = "Here's a draft to start from. Nobody gets it until you send it."

// StoreCampaign drafts an email about an article.
func StoreCampaign(r *web.Request) *web.Response {
	found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	campaign, err := announce.Email(store.Managing(r), found)

	return respond.Moved(r, err, "/admin/marketing/campaigns/"+strconv.FormatInt(campaign.ID, 10), checkDraft)
}

// StoreSocialPost drafts a post about an article for social networks.
func StoreSocialPost(r *web.Request) *web.Response {
	found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	post, err := announce.Post(store.Managing(r), found)

	return respond.Moved(r, err, "/admin/marketing/social/posts/"+strconv.FormatInt(post.ID, 10), checkDraft)
}
