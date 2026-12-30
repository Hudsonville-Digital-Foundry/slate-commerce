# AI assistants

You can let an AI assistant, such as Claude, work with your store. Ask it what sold best last week, and it looks. Tell it to write a better description for your blue mug, and it saves one. It works with what you'd find in the admin yourself: orders, products, stock, customers, discounts, repairs, events, marketing, your website, reports, and settings.

Slate has a server for this built in. It speaks the Model Context Protocol, MCP for short, which most assistants know.

Owners can connect an assistant right away. For anyone else, an owner makes [a role](staff.md#making-your-own-roles) with **Connect AI assistants** ticked.

## Connect Claude

You need a store that's on the internet with `https://`, because Claude calls it from Anthropic's servers.

1. In the admin, open **System**, then **AI assistants**, and copy your store's address for assistants. It ends in `/mcp`.
2. In Claude, open **Customize**, then **Connectors**, and choose **Add custom connector**.
3. Paste the address, and choose **Add**. On a Team or Enterprise plan, an owner of your organization adds it under **Organization settings**, then **Connectors**, and after that you choose **Connect**.
4. Claude sends you to your store. Sign in if you have to, and check that you're connecting the app you think you are.
5. Pick what it may do, and choose **Yes, connect it**.

Now ask it something easy, such as "Which orders do I still have to send?"

### Claude Code

Run this with your own address, then type `/mcp` in Claude Code to sign in:

```sh
claude mcp add --transport http slate https://shop.example.com/mcp
```

Claude Code runs on your own computer, so this also works with a store that only your own network can reach.

### ChatGPT and others

In ChatGPT on the web, open **Plugins**, choose the plus, and then **Add custom MCP server**. Paste the address, and pick **OAuth**. Other assistants call it a connector, an MCP server, or an integration, and most only need the address.

Does yours ask for a token instead? Choose **Make a token** on the **AI assistants** page. Slate shows it once. The assistant has to send it as `Authorization: Bearer` and the token. Anyone who has it can use your store the way you can, so treat it like a password.

## What it can and can't do

An assistant works in your name, and gets as far as you do:

- **Your role counts.** If you can't refund an order, neither can your assistant. When an owner changes your role, your assistant notices right away.
- **Your stores count.** If you only work on [certain stores](staff.md#limiting-someone-to-certain-stores), so does it.
- **Your modules count.** Turn repairs off, and it no longer knows about repairs.
- **You choose whether it can change things.** With **Look things up**, it only reads.

Some things stay yours. An assistant can't add staff, change roles, make API keys, set up email, connect a shop or marketplace, or put passwords and keys in a module. It can't upload files either. When you ask for one of those, it can tell you which page to open.

When it changes something, it leaves the rest of the record alone. Slate checks what it sends just like it checks a form you fill in, and tells it what's wrong.

## Before you let it make changes

- **Read what it wants to do.** Claude asks before it uses a tool, and you can say no. Take your time with refunds, deletions, shipping labels, and anything that emails your customers. Some of those can't be taken back, and labels cost money.
- **Be careful with words from strangers.** An order note, a review, or a name can have text in it that tries to give your assistant orders. If it suddenly wants to do something you never asked for, say no.
- **Think about your customers.** What an assistant looks up goes to the company that runs it, including names, addresses, and what people bought. Check that this fits your privacy policy.
- **Start by looking.** Connect it with **Look things up** first. When you trust it with more, disconnect it and connect it again.

## Disconnect one

Open **System**, then **AI assistants**, and choose **Disconnect**. It stops working right away. Whoever manages staff sees everyone's assistants there, and can disconnect them too.

A new password doesn't disconnect your assistants, so do that here if you think someone got into your account. When you remove someone from your staff, their assistants go with them.

## When it doesn't work

| What you see | What to do |
| :-- | :-- |
| Claude can't reach the address | Open the address in a browser on your phone, with Wi-Fi off. An error in plain text is good: it means your store answers. If nothing comes up, your store isn't on the internet. |
| You have a sign-in from Cloudflare or another service in front of your store | Let `/mcp`, `/mcp/register`, `/mcp/token`, and everything under `/.well-known/oauth-` through without it. Slate checks those itself. Keep it in front of `/admin`. |
| The assistant doesn't know about something | Check that the module is on and that your role allows it. Then start a new chat, or disconnect and connect it again, so that it asks Slate what there is. |
| It says to set up your second step | Your store [asks everyone for one](staff.md#asking-everyone-for-a-second-step). Set yours up in the admin, and the assistant can go on. |
| It says that it asked too much | One person's assistants get 120 requests a minute and 2,000 an hour. Give it a moment. |

## For developers

The address is `/mcp` on your store, over Streamable HTTP. It speaks the 2026-07-28 version of MCP, and the older ones from 2025-03-26 on. It keeps no sessions and sends no streams.

Apps sign in with OAuth: an authorization code with PKCE, refresh tokens that change every time, and either a client ID metadata document or dynamic registration. The scopes are `read` and `write`. An app that asks for nothing gets to ask for both, and the person decides.

A tool does the same as a page or a form of the admin, so amounts are in cents, and errors name the field. For software that runs on its own, without a person who watches, use the [admin API](admin-api.md) instead. Its keys don't depend on anyone's account.
