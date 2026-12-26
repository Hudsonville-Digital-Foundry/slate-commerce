# Events and tickets

Hosting a game night, a workshop, or an open house on a holiday? Put it on your calendar under **Events**, and it shows up on your site next to everything you sell. Most events don't need more than a date and a place. When one does, Slate also does tickets, free or paid, and checks them at the door.

An owner switches on **Events** under **Modules**, where it's on both the **Core** and **Game stores** tabs. If you switch it off later, your site stops showing events and nobody can get new tickets. People who have a ticket can still open it, but you can't check them in until you switch it back on.

## Add an event

Choose **Add an event** under **Events**. You write the text the same way as [a page or a post](website.md#write-one), with drafts and scheduling, and then fill in:

- **Starts** and **Ends**. Leave the end empty if you don't know it yet. Your site then takes the event off the list three hours after it starts.
- **Repeats**, for something you do every week, every two weeks, or every month. A monthly event keeps its weekday, such as the first Saturday. Slate puts dates on the calendar 90 days ahead, and stops at **Last day** if you give one.
- **Place** and **Address**.
- **Getting in**. An event starts out open to anyone, with no sign-up. Choose tickets if you want to know who's coming, if there's only so much room, or if it costs something.

The text follows the usual rules: what you save as a draft stays with your staff until you publish it. The date, the place, and the tickets of a published event are different. People see changes to those as soon as you save, because nobody should drive to the wrong place while a draft waits.

Owners and managers add and change events. All of your [staff](staff.md) can see the calendar, add guests, and check people in.

## Tell people about it

Once the event is published, choose **Draft an email** or **Draft a social post** next to its text. Slate fills in the date, the place, and the price, and you do the rest. [Pages and your blog](website.md#tell-people-about-it) has more about it.

## Change or cancel one date

Open the date under **Events**. **Change this date** moves only that one, or gives it its own number of seats, and the rest of the series stays as it is. **Cancel this date** keeps it on your site, marked as canceled, so that people who planned to come find out. Everyone with a ticket gets an email about a new time or a cancellation.

Did you have to cancel a paid event? The tickets stop working at once, but the money doesn't go back by itself. Refund each order from its own page.

## Tickets

Choose **People with a ticket, free or paid**, and set:

- **Price of a ticket**. Zero makes it free.
- **Seats**, for each date. Leave it empty for no limit. Slate never gives out more tickets than there are seats, even when two people want the last one at the same moment.
- **Most tickets at once**, for one person.

Your site links each date to a page where people enter their name and email address. Paid tickets go through your usual checkout services and make a normal order, with tax if you charge it. While someone is paying, their seats are held.

Everyone gets an email with a link to their tickets. Each ticket has its own code, which works on a phone or on paper. If you link your accounts, people can also keep them in [Apple Wallet or Google Wallet](wallet-tickets.md).

Somebody calls to say they're coming? Open the date and choose **Add someone**. The email address is optional.

### When someone can't make it

People can give back a free ticket on their tickets page, and the seat opens up for somebody else. For a paid ticket, you decide. Refund the whole order, and its tickets stop working and the seats open up. If you refund only part of it, cancel the tickets you mean on the page of the date.

## Check people in

Open **Events** on your phone, sign in, and choose **Check in** at the date. Point the camera at a ticket:

- **Green** means come on in. You see the name, and which ticket it is.
- **Red** means the ticket was used already or isn't good for this event. For a used one, you see when it came in.
- **Yellow** means it isn't on the list your phone has. Slate looks it up.

No camera, or a phone with a dead battery on the other side of the table? Find the name in the list and choose **Let in**. **Undo** takes it back.

### When the internet drops

Keep scanning. The page keeps the guest list on the phone, so it still knows who's good and who was let in already. It saves up the check-ins and sends them when the connection is back, even if you close the page in between and open it again on that phone. Open it once with a connection before the event, and wait until it says **Connected, and ready to go on without internet**.

Two phones that are both offline can't tell each other what they scanned. If the same ticket gets past both, the page tells you once they're back online, under **Worth a look**. With one door and one phone that can't happen.

The camera and working without internet need your store's address to start with `https`, which it does on [a normal installation](install.md). Signing out removes the guest lists from the phone.

## On your site

The [Astro starter](../templates/astro) has the events at `/events`. It's a static site, so point a [webhook](webhooks.md) for `article.published` and `article.unpublished` at your build service, and it builds again when you change an event. Dates that are over disappear by themselves. If your events repeat, build the site at least once a month too, so that it shows the dates that were added since.

On WordPress, the [plugin](wordpress.md#posts-events-and-guides) shows your events, and always has the latest dates.

On a site of your own, use `slate.events` of the [SDK](../packages/storefront), or [the storefront API](storefront-api.md#events).

## Bring your events from Shopify

Shopify has no events, so many stores write a blog post and give it a date in a metafield. When you import [blog posts](csv-files.md#blog-posts-and-pages) and a row has a date in `Metafield: event.date`, Slate makes it an event instead of a post. `Metafield: event.location` becomes its place.

The file says when an event is, but not in which time zone. Open each one, look over the time, and save it once. Slate then knows that it takes place where you are.
