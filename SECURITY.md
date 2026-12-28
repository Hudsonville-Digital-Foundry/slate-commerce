# Security policy

## Reporting a problem

Please don't open a public issue for a security problem. Write to <security@hudsonvilledigital.com> instead, with:

- What you found, and which version of Slate it is in (`./slate status` shows it)
- The steps to see it happen
- What someone could do with it, as far as you can tell

Leave real customers' details and real keys out of what you send.

We read every report and answer as soon as we can. We'll tell you whether we can confirm the problem and what we plan to do, and we'll name you in the release notes when it is fixed, unless you'd rather we didn't.

## Which versions get fixes

Slate is in early development. Fixes go into the next release, so the latest version is the one to run. [Automatic updates](docs/updating.md#automatic-updates) install it for you.

## How we check what Slate is built from

Every change is checked for known vulnerabilities in the Go and npm packages it uses, and in Slate's own container. The same checks run every day, along with a look at the Postgres and Caddy containers, so we hear about new problems even when the code hasn't changed.

## Running a store

[Keeping your store secure](docs/security.md) says what Slate does to protect a store, and what is yours to do.
