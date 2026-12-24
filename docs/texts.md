# Text messages

Slate can text customers who asked for it: on their birthday, when they have enough points for a [reward](rewards.md), and when you have news. It needs an account at a text service, which charges for each text. Slate works with Twilio, and [modules](modules.md#text-services) can add others.

Nothing is sent until an owner connects the service, and each automatic text is off until you switch it on.

## Setting it up

1. Make an account at [Twilio](https://www.twilio.com) and buy a phone number.
2. In the US, [register your business and what you send](https://www.twilio.com/en-us/phone-numbers/a2p-10dlc) in the Twilio console. Carriers don't deliver texts from numbers that aren't registered.
3. In Slate, an owner switches on **Twilio** under **Modules**, with the account SID, the auth token, and the number.
4. Open **Marketing**, then **Text messages**. Copy the address under **Who gets texts**. In the Twilio console, open your number and enter it as the webhook for when a message comes in. If your number is in a messaging service, enter it there.
5. Check the time zone and the hours, and save the settings.
6. Text **JOIN** to your number from your own phone. You should get an answer within a minute, and appear in the count of people who joined.

Slate has to be on the internet with https for this, because Twilio tells it what people reply.

## Who gets texts

Only people whose own phone said so:

- **At the counter.** They text the word to join to your number. Put up the sign that **Text messages** shows, with all of its words, because that is what they agree to.
- **Online.** They enter their number in [their account](customers.md#accounts). Slate sends one text that asks them to reply with the word. Without that reply they get nothing more, because anyone can type anyone's number.

Agreeing to marketing emails, giving a phone number at checkout and [importing](csv-files.md) customers don't count. Staff can't sign anyone up. People who agreed to texts in another system, such as TapMango, have to join again.

Slate keeps when each number joined or stopped, how, and the words that it agreed to.

Slate looks for the customer whose phone number joined. If exactly one has it, they get texts about their birthday and points. Someone it doesn't know still gets the texts that you write to everyone.

## Stopping

STOP ends the texts at once, also while the module is off. So do words such as END, QUIT, CANCEL, and UNSUBSCRIBE at the start of a text, and **Stop texts** in the customer's account.

Read what else people text you, under **What people texted you**. When someone asks in their own words, by email, or in the store, enter their number under **Stop someone's texts**.

Someone who stopped and wants texts again has to text START. Twilio blocks your texts to them until they do.

## What Slate sends

| | When |
| :-- | :-- |
| Birthday | On the day, if you know the customer's [birthday](rewards.md#extra-points) |
| Enough points | When new points are enough for a reward. Once for each reward, until they use points |
| Texts that you write | Now or at a time that you choose, to everyone who joined or to a [segment](marketing.md#segments) |

Each text starts with your store's name and ends with how to stop. `{first_name|there}` becomes someone's first name, or the word after the line.

These only go out during the hours in the settings, from 10 in the morning to 8 in the evening unless you change it. A text that you schedule outside of them waits until they start. The hours are those of your store, so choose ones that also suit customers in other time zones. In the US, nobody may get marketing texts before 8 in the morning or after 9 in the evening where they are.

Answers to someone who joins, stops, or asks for HELP go out right away.

## What it costs

A text of up to 160 characters counts as one. Longer ones count as several, and emojis or curly quotes bring the limit down to 70. The form shows how many a text counts as. [Twilio's prices](https://www.twilio.com/en-us/sms/pricing/us) come on top of the number and the registration.

## Good to know

- Slate never sends a text twice. When Twilio's answer gets lost, the text is marked as failed, although it may have arrived.
- **Latest texts** says why a text didn't arrive, as far as Twilio tells.
- The word to join, STOP, and HELP are in English.
- The [WordPress plugin](wordpress.md) and the [Astro starter](../templates/astro) show the form in the account. A storefront of your own uses `account.texts`, `account.requestTexts` and `account.stopTexts` of the [SDK](../packages/storefront), and has to show the wording that comes with them.
- Slate has never sent a text through Twilio itself, only through a simulated one.

> [!IMPORTANT]
> The words that Slate suggests follow the federal rules in the US as we read them. States and other countries have their own. Have someone who knows the law check your texts and how people join before you start.
