# Text messages

Wish a customer a happy birthday, tell them they've got enough points for a [reward](rewards.md), or let everyone know that the new set is in. Slate can text the customers who asked for it. You'll need an account at a text service, which charges for each text. Slate works with Twilio, and [modules](modules.md#text-services) can add others.

Nothing goes out until an owner connects the service, and each automatic text stays off until you switch it on.

## Setting it up

1. Make an account at [Twilio](https://www.twilio.com) and buy a phone number.
2. In the US, [register your business and what you send](https://www.twilio.com/en-us/phone-numbers/a2p-10dlc) in the Twilio console. Carriers don't deliver texts from numbers that aren't registered.
3. In Slate, an owner switches on **Twilio** under **Modules**, with the account SID, the auth token, and the number.
4. Open **Marketing**, then **Text messages**. Copy the address under **Who gets texts**. In the Twilio console, open your number and enter it as the webhook for when a message comes in. If your number is in a messaging service, enter it there.
5. Check the time zone and the hours, and save the settings.
6. Text **JOIN** to your number from your own phone. You should get an answer within a minute, and appear in the count of people who joined.

Your Slate has to be on the internet with https for this, because that's how Twilio passes on what people reply.

## Who gets texts

Only people whose own phone said so:

- **At the counter.** They text the word to join to your number. Put up the sign that **Text messages** shows, with all of its words, because that is what they agree to.
- **Online.** They enter their number in [their account](customers.md#accounts). Slate sends one text that asks them to reply with the word. If they don't reply, they won't hear from you again, because anyone can type in anyone's number.

Agreeing to marketing emails, giving a phone number at checkout and [importing](csv-files.md) customers don't count, and your staff can't sign anyone up. People who agreed to texts in another system, such as TapMango, have to join again.

Slate keeps a record of when and how each number joined or stopped, and the words it agreed to.

When a number joins, Slate looks for the customer it belongs to. If exactly one customer has it, they get the texts about their birthday and points too. If Slate doesn't know who it is, they still get the texts you write to everyone.

## Stopping

When someone texts STOP, their texts end right away, even while the module is off. So do words such as END, QUIT, CANCEL, and UNSUBSCRIBE at the start of a text, and **Stop texts** in the customer's account. Slate checks for that right before each text goes out, so one that was already waiting doesn't go either. The only things they still get are a text that confirms they've stopped, and an answer if they text HELP. If Twilio says that a number has blocked you, Slate counts that as a stop too.

To see whether someone gets your texts, open them under **Customers**. It says whether they joined, stopped, or haven't replied yet, and since when. If you have several stores, you'll see that for each one.

Not everyone uses the magic word, so read what else people text you under **What people texted you**. When someone asks you to stop in their own words, by email, or in the store, enter their number under **Stop someone's texts**.

If someone changes their mind and wants texts again, they have to text START. Twilio blocks your texts to them until they do.

## What Slate sends

| | When |
| :-- | :-- |
| Birthday | On the day, if you know the customer's [birthday](rewards.md#extra-points) |
| Enough points | When their new points are enough for a reward. They hear about each reward once, until they use some points |
| Texts that you write | Now or at a time you choose, to everyone who joined or to a [segment](marketing.md#segments) |

Each text starts with your store's name and ends with how to stop. `{first_name|there}` becomes someone's first name, or the word after the line.

These only go out during the hours in the settings, from 10 in the morning to 8 in the evening unless you change it. A text that you schedule outside of them waits until they start. They go by your store's clock, so choose hours that also suit customers in other time zones. In the US, nobody may get marketing texts before 8 in the morning or after 9 in the evening where they are.

Answers to someone who joins, stops, or asks for HELP go out right away.

## What it costs

A text of up to 160 characters counts as one. Longer ones count as several, and emojis or curly quotes bring the limit down to 70. The form shows how many a text counts as. [Twilio's prices](https://www.twilio.com/en-us/sms/pricing/us) come on top of the number and the registration.

## Several stores

If you run [several stores](stores.md), each one that sends texts needs a phone number of its own. The number under **Modules** is your first store's. For another store:

1. Buy a number in the same Twilio account, and register it too.
2. In the Twilio console, enter the same webhook address for it as for your first number.
3. In Slate, choose the store in the menu, then open **Marketing** and **Text messages**.
4. Enter the number under **Phone number**, check the other settings, and save.

People join each store on their own. When someone texts STOP to one, the others can still text them if they joined those too. For now, you can only write to a segment in your first store. The others text everyone who joined.

## Good to know

- Slate never sends a text twice. If Twilio's answer gets lost on the way, Slate marks the text as failed, even though it may have arrived.
- **Latest texts** tells you why a text didn't arrive, if Twilio gives a reason.
- The word to join, STOP, and HELP are in English.
- The [WordPress plugin](wordpress.md) and the [Astro starter](../templates/astro) show the form in the account. If you've built your own storefront, use `account.texts`, `account.requestTexts`, and `account.stopTexts` from the [SDK](../packages/storefront), and show the wording that comes with them.
- We've only tried this with a simulated Twilio so far. Slate has never sent a text through the real one.

> [!IMPORTANT]
> The words that Slate suggests follow the federal rules in the US as we read them. States and other countries have their own. Have someone who knows the law check your texts and how people join before you start.
