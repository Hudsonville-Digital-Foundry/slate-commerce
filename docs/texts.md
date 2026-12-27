# Text messages

Tell a customer that their order shipped or their repair is ready, wish them a happy birthday, or let everyone know that the new set is in. Slate can text the customers who asked for it, and text them a code to sign in with. You'll need an account at a text service, which charges for each text. Slate works with Twilio, and [modules](modules.md#text-services) can add others.

Nothing goes out until an owner connects the service, and texts about orders, repairs, birthdays, and points stay off until you switch them on. Codes to sign in are the exception: once the service is connected, customers can ask for those.

## Setting it up

1. Make an account at [Twilio](https://www.twilio.com) and buy a phone number.
2. In the US, [register your business and what you send](https://www.twilio.com/en-us/phone-numbers/a2p-10dlc) in the Twilio console. List every kind you'll send there: marketing, updates about orders and repairs, and codes to sign in. Carriers don't deliver texts from numbers that aren't registered.
3. In Slate, an owner switches on **Twilio** under **Modules**, with the account SID, the auth token, and the number.
4. Open **Marketing**, then **Text messages**. Copy the address under **Who gets texts**. In the Twilio console, open your number and enter it as the webhook for when a message comes in. If your number is in a messaging service, enter it there.
5. Check the time zone and the hours, and save the settings.
6. Text **JOIN** to your number from your own phone. You should get an answer within a minute, and appear in the count of people who joined.

Your Slate has to be on the internet with https for this, because that's how Twilio passes on what people reply.

## Orders, repairs, and codes

These aren't marketing, so people ask for them separately, and nobody who wants to know about their order ends up on your marketing list.

| | Who asks for them | When they go out |
| :-- | :-- | :-- |
| Orders | The shopper, with a box at checkout that starts out empty | When the order is confirmed, sent, or refunded |
| Repairs | You ask the customer when you take in the device, and check the box on the [repair](repairs.md) | When you have the device, with the estimate, and when it's ready, each time you choose to tell them |
| Codes | The customer, in [their account](customers.md#accounts), where they confirm their number with a first code | When they ask for one to sign in |

Open **Marketing**, then **Text messages**, and switch on texts about orders and repairs in the settings. Agreeing counts for that one order or repair, and Slate writes down when it happened and the words they agreed to. The emails go out as well, because a text can get lost.

These texts go out at any time of day, since people are waiting for them. Each one links to the page of the order or the repair. The admin shows that a code went out, but never the code itself.

Someone who asks for a code by text gets it by email instead if your text service is down or won't take their number. So nobody is locked out when Twilio is having a bad day.

Your staff can get codes by text too, as the [second step](staff.md#a-second-step-when-you-sign-in) when they sign in.

### A second number

If you send marketing too, get a second number for all of this. When someone texts STOP, Twilio blocks everything from the number they sent it to. With one number, a customer who has had enough of your marketing won't hear that their repair is ready either.

1. Buy another number in the same Twilio account, and register it for these updates. Keep it out of the messaging service that your marketing number is in, because STOP can block the whole service.
2. In the Twilio console, enter the same webhook address for it as for your first number.
3. Enter it under **Second number** in the settings, and save.

Now STOP to the marketing number only ends marketing, and STOP to the second number only ends the rest.

## Who gets marketing texts

Only people whose own phone said so:

- **At the counter.** They text the word to join to your number. Put up the sign that **Text messages** shows, with all of its words, because that is what they agree to.
- **Online.** They enter their number in [their account](customers.md#accounts). Slate sends one text that asks them to reply with the word. If they don't reply, they won't hear from you again, because anyone can type in anyone's number.

Agreeing to marketing emails, giving a phone number at checkout, asking for texts about an order, and [importing](csv-files.md) customers don't count, and your staff can't sign anyone up. People who agreed to texts in another system, such as TapMango, have to join again.

Slate keeps a record of when and how each number joined or stopped, and the words it agreed to.

When a number joins, Slate looks for the customer it belongs to. If exactly one customer has it, they get the texts about their birthday and points too. If Slate doesn't know who it is, they still get the texts you write to everyone.

## Stopping

When someone texts STOP, everything you send from that number ends right away, even while the module is off. With one number, that's marketing, orders, repairs, and codes. With [two](#a-second-number), it's only what that number is for. So do words such as END, QUIT, CANCEL, and UNSUBSCRIBE at the start of a text. **Stop texts** in the customer's account only ends marketing. Slate checks for that right before each text goes out, so one that was already waiting doesn't go either. The only things they still get are a text that confirms they've stopped, and an answer if they text HELP. If Twilio says that a number has blocked you, Slate counts that as a stop too.

To see whether someone gets your texts, open them under **Customers**. It says whether they joined, stopped, or haven't replied yet, and since when. If you have several stores, you'll see that for each one.

Not everyone uses the magic word, so read what else people text you under **What people texted you**. When someone asks you to stop in their own words, by email, or in the store, enter their number under **Stop someone's texts**. That ends every kind of text from your store.

If someone changes their mind and wants texts again, they have to text START. Twilio blocks your texts to them until they do. START doesn't sign anyone up for marketing who never joined it.

## What marketing Slate sends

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

If you run [several stores](stores.md), each one that sends texts needs a phone number of its own, and can have a [second one](#a-second-number). The number under **Modules** is your first store's. For another store:

1. Buy a number in the same Twilio account, and register it too.
2. In the Twilio console, enter the same webhook address for it as for your first number.
3. In Slate, choose the store in the menu, then open **Marketing** and **Text messages**.
4. Enter the number under **Phone number**, check the other settings, and save.

People join each store on their own. When someone texts STOP to one, the others can still text them if they joined those too. Each store has its own segments.

## Good to know

- Slate never sends a text twice. If Twilio's answer gets lost on the way, Slate marks the text as failed, even though it may have arrived.
- **Latest texts** tells you why a text didn't arrive, if Twilio gives a reason.
- The word to join, STOP, and HELP are in English.
- The [WordPress plugin](wordpress.md) and the [Astro starter](../templates/astro) show the form in the account. If you've built your own storefront, use `account.texts`, `account.requestTexts`, and `account.stopTexts` from the [SDK](../packages/storefront), and show the wording that comes with them. The SDK also has [codes by text](../packages/storefront#accounts). The box at checkout is there already, because Slate hosts that page.
- We've only tried this with a simulated Twilio so far. Slate has never sent a text through the real one.

> [!IMPORTANT]
> The words that Slate suggests follow the federal rules in the US as we read them. States and other countries have their own. Have someone who knows the law check your texts and how people join before you start.
