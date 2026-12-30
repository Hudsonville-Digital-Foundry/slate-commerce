# Laravel for Go Application

This is a full-stack Laravel for Go application with an Inertia + React + TypeScript + Tailwind frontend.

## Project Layout

- `bootstrap/app.go` — Application options (`bootstrap.Options()`), routes, middleware, database drivers, migrations, seeders, commands, schedule, listeners, jobs, and services.
- `routes/` — Route definitions (`web.go`, `api.go`, `channels.go`).
- `handlers/` — Request handler packages organized by resource.
- `models/` — Database models (and `CurrentUser`).
- `services/` — Application services built in `services.New` and accessed via `services.From(ctx)`.
- `commands/` — Console commands and scheduled tasks.
- `jobs/` — Queued jobs.
- `events/` & `listeners/` — Application events and listeners.
- `database/` — Migrations, seeders, and factories.
- `resources/js/pages/` — Inertia React page components.
- `tests/feature/` — Feature and direct component tests using `tests.New(t)`.

## Commands

- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Posts`)
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `go run . <command>` if the `laravel` CLI is not installed
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Typecheck frontend: `npm run types:check`
- Run frontend tests: `npm test`
- Lint/format frontend: `npm run check` / `npm run check:fix`
- Build frontend assets: `npm run build` (or `npm run build:ssr` for SSR)

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's authorization policy alongside the model (or in `policies/` if the project uses one), and group small sets of events or listeners together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- The admin's menu is in `resources/js/lib/menu.ts`. A new page usually joins an area there as a tab, which `PageHeader` shows, instead of getting a menu item of its own. Keep a setting with the thing it changes: what shoppers see on the site goes under Website, for example, and not with the feature that needed it first.
- Staff use the admin on their phones, so look at a new page at 390 pixels wide. `Table` turns into a list there: give cells a `phone` place, or the table `scroll` when it only makes sense as a grid. `PageHeader` with `saves` keeps Save in reach on a long form, and buttons and fields take their height from `--control` in `resources/css/app.css`. Staff pages outside `pages/Admin` go in `webapp.IsStaffPage`, and under `/admin`, or the installed app opens a browser for them.
- Pages for customers have the store's own look (`resources/js/lib/branding.ts`). Put a new one in `StorePage` or `CheckoutPage`, and take every color from the classes in `resources/css/app.css`, such as `bg-primary`.
- Emails render `mail::layout`, and get the store's look from the view function `look` (`actions/branding/emails.go`). Take colors from it instead of writing them out, and use the parts in `resources/views/mails/parts` for what someone ordered, what it comes to, and addresses. Write amounts with `money.Show`, and get pictures from `images.ForMail`. Background work has no store of its own, so send with `store.With` when an email is about one.
- When a store can't open without something new, such as another account or setting, add a step to `readiness/readiness.go` and its words to `resources/js/lib/setup.ts`. That puts it on the list on Home and in the guided setup.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Write for people the way a friendly person who knows shop software talks across the counter: plain and conversational, never stiff. Say "you" and "your shop", use contractions, and vary how long sentences are. Describe a moment in a shop ("when you ring up the last one, it comes off your website too") instead of a string of abstract nouns. Michael's examples for the tone are Mailchimp and Slack: plainspoken, warm, and clear before clever. Take the tone from them, never their wording. A dry line now and then is welcome on the marketing pages. Keep jokes out of guides about backups and security, and out of error messages, where the reader may be having a bad day. No slogans, sentence fragments for effect, hype, or em dashes. Read it out loud: if you wouldn't say it to a shop owner, rewrite it. Guides keep their clear numbered steps, and nothing gets less true or less honest about what is untested to sound better.
- In everything people read (the website, `docs/`, the README, the admin, emails), put a comma before the "and" or "or" that ends a list of three or more: "products, stock, and orders". Two things joined by "and" get no comma.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `mailtest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

## Migrations and updates

An update runs the old and the new version side by side on one database, and `./slate rollback` puts the old version on the new database (`deploy/slate`). So until the next major version, a migration must leave everything that an earlier release reads or writes working:

- Add tables and columns, with a default or nullable. Never drop, rename or narrow one, and don't change what stored values mean.
- Stop using a column in the code first, and drop it in the next major version.
- `database/compatibility/check.sh` compares with the last release in CI, and before a release is published. It can't see a new kind of value in an old column, such as another status, so think of that yourself. `check.sh` explains what to do before a major version, and when a problem it reports is harmless.
- A test version such as v0.1.0-beta.1 isn't an earlier release here: what is new since the last release may still change in any way, because an update from a test version closes the store. But that store keeps its data, so change it with a new migration. Never edit, rename, or remove a migration that a test version has.
- Give new tables `TimestampsTZ()`, and new moments `TimestampTZ()`.
- Never delete a row of `products`, `variants` or `locations`: orders and the stock ledger refer to them. Use `models.Delete`, and start queries with `models.Kept` to leave out what was deleted.
- A restored backup starts paused (`pause/pause.go`). Send every request to another service with `httpclient`, and wrap ticks that a package adds in `pause.Quiet`, so that the pause covers them.
- Background work may run in both versions at once. Take work with a lock or a claim, and let it start over when the server stops halfway.

## What's new

After an update, staff see what changed since they last looked (`whatsnew/`). A pull request that adds or changes something staff will notice adds a note about it in the same pull request:

- Add it to the release at the top of `whatsnew/notes.go`. If that version has a tag already, start the next one above it. `release.yml` refuses a version without notes.
- Say what someone can do now and where to find it, in one or two sentences. Leave out what only developers notice.
- `For` lists the permissions of the people it's about, and `Desk` is for pages that come with a module. `Guide` is the file in `docs/`.

## AI assistants

Assistants work with the store through the MCP server in `mcp/`. Its tools call the admin's own routes, so permissions, checks, and messages are those of the admin.

- A new admin route needs a tool in `mcp/tools_*.go`, or a reason in `mcp/without.go` not to have one. A test fails otherwise. Leave out what hands out access, such as staff, keys, and passwords.
- Run `go generate ./mcp` when a route or a form changed. It writes down what the forms take in `mcp/inputs.json`, with the comments of their fields, which assistants read.
- A tool for a `PUT` names the page in `From` that shows the record, so that what an assistant leaves out stays. Without one the tool asks for every field, which is only right for a value or two, or when the ID in the route isn't enough to open that page. When that page shows a field under another name, say so in `Called`. Add the record to `TestAnUpdateKeepsWhatNobodyMentioned`.
- Say in `Text` what comes of it, such as an email to the customer, and set `Reaches`.

## The tour

New staff learn their work in a practice store (`resources/js/lib/practice/`). It shows the real pages with made-up data, and answers every request in the browser, so nothing reaches the server.

- A change to a page that a lesson uses may need the same change in `store.ts`, which stands in for the handlers, or in `lessons.ts`, which finds buttons and fields by their words. `tests/e2e/practice.spec.ts` walks through every lesson.
- A new part of the menu needs a line in `areas` in `lessons.ts`. A new job that staff do every day deserves a lesson, with the permissions it needs.
- Keep requests in pages going through Inertia (`router`, `useForm`, `useHttp`), so that the practice store can catch them.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + React + TypeScript pages, forms, shared props, and Vite Plus assets.
- `upgrading-laravel-go` — Upgrading `go.laravel.com` to the latest release and applying applicable changes from the bundled `docs/upgrade.md`.
