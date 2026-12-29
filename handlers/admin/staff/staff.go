package staff

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/secondstep"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/staff"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// person is someone in the list, with whether whoever looks at it may change
// their account.
type person struct {
	models.User

	// Has is the ID of their role in the list of options.
	Has  string `json:"has"`
	Mine bool   `json:"mine"`
	// SecondStep is whether they need a code to sign in.
	SecondStep bool `json:"second_step"`
}

// option is a role that someone can get. ID is what the form sends: the name of a
// built-in role, or the ID of one that someone made.
type option struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Mine is whether the person who looks may hand it out.
	Mine bool `json:"mine"`
}

func Index(r *web.Request) *web.Response {
	users, err := model.Query[models.User]().OrderBy("name").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	roles, err := model.Query[models.Role]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	options := []option{}
	for _, role := range access.BuiltIns {
		options = append(options, option{role.ID, role.Name, may(r, role.ID, access.BuiltIn(role.ID))})
	}
	for _, role := range roles {
		options = append(options, option{strconv.FormatInt(role.ID, 10), role.Name, may(r, models.RoleFulfillment, access.OfRole(role))})
	}

	guarded, err := secondstep.Guarded(r)
	if err != nil {
		return web.Fail(err)
	}

	people := make([]person, len(users))
	for i, user := range users {
		mine, err := mayChange(r, user)
		if err != nil {
			return web.Fail(err)
		}
		people[i] = person{user, access.RoleOf(user), mine, slices.Contains(guarded, user.ID)}
	}

	required, err := secondstep.Required(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Staff/Index", inertia.Props{
		"users": people, "roles": options, "only_logged": marketing.OnlyLogged(r), "second_step_required": required,
		"owner": models.CurrentUser(r).Role == models.RoleOwner,
	})
}

// may reports whether whoever is signed in can hand out a role, or touch the
// account of someone who has it. Only owners decide about owners.
func may(r *web.Request, role string, theirs *access.Access) bool {
	if role == models.RoleOwner {
		return models.CurrentUser(r).Role == models.RoleOwner
	}

	return access.From(r).Covers(theirs)
}

func mayChange(r *web.Request, user models.User) (bool, error) {
	theirs, err := access.Of(r, user)

	return err == nil && may(r, user.Role, theirs), err
}

// find returns the member of staff in the address, if whoever is signed in may
// change their account.
func find(r *web.Request) (models.User, *web.Response) {
	user, err := model.FromRoute[models.User](r)
	if err != nil {
		return user, web.Fail(err)
	}

	mine, err := mayChange(r, user)
	if err != nil {
		return user, web.Fail(err)
	}
	if !mine {
		return user, web.Invalid("user", user.Name+" can do more than you can, so you can't change their account. Ask an owner.")
	}

	return user, nil
}

type form struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Role     string `json:"role"`
	Password string `json:"password"`
	// StoreIDs are the only stores that they work on, or nil for all of them.
	StoreIDs []int64 `json:"store_ids"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Role, rule.Required),
		rule.Field(&f.Password, rule.Min(12), hash.Password),
	)
}

func Store(r *web.Request) *web.Response { return save(r, models.User{}) }

func Update(r *web.Request) *web.Response {
	user, refusal := find(r)
	if refusal != nil {
		return refusal
	}

	return save(r, user)
}

func save(r *web.Request, user models.User) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	if user.ID == 0 && f.Password == "" && marketing.OnlyLogged(r) {
		return web.Invalid("password", "Slate can't send emails yet, so choose a password for this person.")
	}

	before := access.RoleOf(user)
	if refusal := assign(r, &user, f.Role); refusal != nil {
		return refusal
	}
	if user.ID == models.CurrentUser(r).ID && access.RoleOf(user) != before {
		return web.Invalid("role", "You can't change your own role. Ask an owner.")
	}

	if refusal := limit(r, &user, f.StoreIDs); refusal != nil {
		return refusal
	}

	email := strings.ToLower(f.Email)
	moved := user.Email != email
	user.Name, user.Email = f.Name, email

	if f.Password != "" {
		if user.Password, err = hash.Make(r, f.Password); err != nil {
			return web.Fail(err)
		}
		user.InvitedAt = nil
	}

	// Without a password nobody can sign in, so a new account has to be invited...
	invite := f.Password == "" && moved && (user.ID == 0 || user.InvitedAt != nil)

	err = db.Transaction(r, func(ctx context.Context) error {
		if err := models.Save(ctx, user.ID, &user); err != nil {
			return err
		}

		if invite {
			return staff.Invite(ctx, &user, models.CurrentUser(r).Name)
		}

		if moved || f.Password != "" {
			return staff.Forget(ctx, user.ID)
		}

		return nil
	})
	if db.IsUniqueViolation(err) {
		return web.Invalid("email", "Someone already uses this email address.")
	}

	if invite {
		return respond.Saved(r, err, "We're emailing "+user.Name+" an invitation.")
	}

	return respond.Saved(r, err, "Staff member saved.")
}

// assign gives someone the role that was chosen in the form.
func assign(r *web.Request, user *models.User, chosen string) *web.Response {
	theirs := access.BuiltIn(chosen)
	user.Role, user.RoleID = chosen, nil

	if !access.IsBuiltIn(chosen) {
		id, _ := strconv.ParseInt(chosen, 10, 64)

		role, err := model.Find[models.Role](r, id)
		if db.IsNotFound(err) {
			return web.Invalid("role", "Choose one of the roles.")
		}
		if err != nil {
			return web.Fail(err)
		}

		theirs = access.OfRole(role)
		user.Role, user.RoleID = models.RoleFulfillment, &role.ID
	}

	if !may(r, user.Role, theirs) {
		return web.Invalid("role", "This role can do more than you can, so an owner has to hand it out.")
	}

	return nil
}

// limit keeps someone to the stores that were chosen in the form, or gives them
// every store when that is nil.
func limit(r *web.Request, user *models.User, chosen []int64) *web.Response {
	if chosen == nil || user.Role == models.RoleOwner {
		user.StoreIDs = nil

		return nil
	}

	if user.ID == models.CurrentUser(r).ID {
		return web.Invalid("store_ids", "You can't limit your own account. Ask an owner.")
	}

	stores, err := store.All(r)
	if err != nil {
		return web.Fail(err)
	}

	ids := []int64{}
	for _, s := range stores {
		if slices.Contains(chosen, s.ID) {
			ids = append(ids, s.ID)
		}
	}
	if len(ids) == 0 {
		return web.Invalid("store_ids", "Choose at least one store.")
	}

	user.StoreIDs = new(db.NewJSON(ids))

	return nil
}

// StoreInvitation sends someone a new link, for when the last one ran out or got
// lost.
func StoreInvitation(r *web.Request) *web.Response {
	user, refusal := find(r)
	if refusal != nil {
		return refusal
	}

	if user.InvitedAt == nil {
		return web.Invalid("user", user.Name+" has a password already.")
	}

	return respond.Saved(r, staff.Invite(r, &user, models.CurrentUser(r).Name), "We're emailing "+user.Name+" a new invitation.")
}

// StoreSecondStepReset helps someone who lost their phone. For yourself, that takes
// your password, under your own account.
func StoreSecondStepReset(r *web.Request) *web.Response {
	user, refusal := find(r)
	if refusal != nil {
		return refusal
	}

	if user.ID == models.CurrentUser(r).ID {
		return web.Invalid("user", "Turn off your own second step under your name at the bottom of the menu.")
	}

	required, err := secondstep.Required(r)
	if err != nil {
		return web.Fail(err)
	}

	message := user.Name + " can sign in with only their password now."
	if required {
		message = user.Name + " can sign in with their password now, and has to set up a new second step right after."
	}

	return respond.Saved(r, secondstep.TurnOff(r, user.ID), message)
}

type secondStepForm struct {
	Required        bool   `json:"required"`
	CurrentPassword string `json:"current_password"`
}

func (f *secondStepForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.CurrentPassword, rule.Required, auth.CurrentPassword))
}

// UpdateSecondStep decides whether everyone needs a second step. That includes
// the owners, so only they can.
func UpdateSecondStep(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := auth.Allow(user.Role == models.RoleOwner); err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[secondStepForm]()
	if err != nil {
		return web.Fail(err)
	}

	if !f.Required {
		return respond.Saved(r, secondstep.Require(r, false), "Everyone can choose for themselves now.")
	}

	step, err := secondstep.Of(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if !step.On() {
		return web.Invalid("current_password", "Turn on your own second step first, under your name at the bottom of the menu.")
	}

	return respond.Saved(r, secondstep.Require(r, true), "Everyone needs a second step now. Whoever doesn't have one sets it up on the next page they open.")
}

func Destroy(r *web.Request) *web.Response {
	user, refusal := find(r)
	if refusal != nil {
		return refusal
	}

	if user.ID == models.CurrentUser(r).ID {
		return web.Invalid("user", "You can't remove yourself.")
	}

	return respond.Saved(r, model.Delete(r, &user), "Staff member removed.")
}
