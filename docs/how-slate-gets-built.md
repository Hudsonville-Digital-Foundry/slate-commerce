# How Slate gets built

Most of Slate's code and guides are written by Claude, Anthropic's AI. You'd find that out from the commits anyway, so we'd rather tell you here, along with what a person checks and what nobody does.

## Why it exists

Slate comes from someone who needs it. The person behind it is a professional engineer and freelance IT consultant who also owns a small business, and is building Slate for real clients and for shops of their own. Betas are already set up for a client's store and for one of those side projects. One of them has taken its first real card payment, as a test. Neither relies on Slate for its orders yet, but that's where both are headed.

So this isn't a weekend experiment that gets dropped once it's online. When something in Slate is annoying or missing, we're the first ones who have to live with it.

## Who does what

- **A person runs the project.** The engineer decides what Slate should do and what gets built next, and has the last word on what goes in.
- **Claude does most of the writing.** That covers the code, the tests, and the guides, this page included.
- **No person reads the code line by line.** The engineer checks the result, not the code itself.

## What gets checked

Before a change goes in, the engineer checks that it does what was asked, that it fits where Slate is going, and that the automated checks passed. Those run on every pull request, and they:

- Test the server, the admin, the storefront SDK, and the WordPress plugin
- Build Slate and install it, then update it, break it on purpose, go back, and restore a backup
- Look for known vulnerabilities in the packages that Slate uses, and in the container it runs in
- Look for mistakes in types and formatting, and for broken links on this site

Codex, OpenAI's coding AI, reviews pull requests too and points out what looks wrong to it. That's one AI checking another's work. It's a useful second look, but it isn't the same as a person reading the code.

You can see the result of every run [on GitHub](https://github.com/Hudsonville-Digital-Foundry/slate-commerce/actions).

## What that doesn't cover

Claude writes most of the tests too, so a test can miss the same thing that the code did. Most tests also talk to simulated versions of services such as Stripe and eBay, though each release has to take a payment in Stripe's own test mode first. And Slate [hasn't had a security review](security.md) by anyone outside the project.

That's a big part of why we call Slate an early beta and ask you not to sell with it yet. [What's ready](status.md) lists what still needs a try in the real world.

## If you'd like to help

The code is all [on GitHub](https://github.com/Hudsonville-Digital-Foundry/slate-commerce), so you can read any part of it before you trust it. If you're an engineer, a second pair of eyes is about the most useful thing you could give us. If you're not, you can [help test Slate](help-test.md) without writing any code.

Found something wrong? [Open an issue](https://github.com/Hudsonville-Digital-Foundry/slate-commerce/issues). If it's a security problem, please [tell us privately](security.md#reporting-a-problem-in-slate) instead.
