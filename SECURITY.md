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

GitHub's CodeQL also looks for security mistakes in Slate's own code, for every change and once a week. It doesn't read PHP, so the WordPress plugin isn't part of that.

## Checking that a download came from us

From v0.1.0-beta.9 on, everything in a release is signed. With [GitHub's command line tool](https://cli.github.com), you can check that a file or the container was built by this repository, and that nobody changed it since:

```shell
gh attestation verify install.sh --repo Hudsonville-Digital-Foundry/slate-commerce
gh attestation verify oci://ghcr.io/hudsonville-digital-foundry/slate-commerce:v0.1.0-beta.9 --repo Hudsonville-Digital-Foundry/slate-commerce
```

Each release also comes with a list of the software inside it, in the SPDX format that security scanners read: `slate.spdx.json` for the container, and `slate-admin.spdx.json` for the admin.

## Running a store

[Keeping your store secure](docs/security.md) says what Slate does to protect a store, and what is yours to do.
