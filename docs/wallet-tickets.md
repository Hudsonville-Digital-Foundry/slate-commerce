# Tickets in Apple Wallet and Google Wallet

People can keep their [event tickets](events.md) in the wallet on their phone, where the ticket shows up on the lock screen on the day itself. This is optional. Every ticket already has a code that works on a phone or on paper, so skip this page if that's enough for you.

Apple and Google both want to know whose tickets these are, so you link accounts of your own. You can link one of them, or both. With [several stores](stores.md), each store has its own accounts.

> [!WARNING]
> Slate makes these tickets the way Apple and Google describe them, but nobody has opened one on a real phone yet. Get a test ticket and add it to your own wallet before you tell customers about it. Then [tell us how it went](help-test.md).

## What it costs

- **Apple** needs a membership in the [Apple Developer Program](https://developer.apple.com/programs/), which was $99 a year in December 2026.
- **Google** doesn't name a price for an issuer account in its guide.

## Apple Wallet

You need to be the Account Holder or an Admin of your Apple developer account.

1. In Slate, open **Events**, then **Apple and Google Wallet**, and choose **Download the request**. Slate makes a key for you and keeps it. The request is the part that Apple needs.
2. Sign in to [Certificates, Identifiers & Profiles](https://developer.apple.com/account/resources) at Apple. Choose **Identifiers**, then the add button (+).
3. Select **Pass Type IDs**. Enter a description, such as *Event tickets*, and an identifier that starts with `pass.`, such as `pass.com.example.tickets`. Choose **Continue**, then **Register**.
4. Choose **Certificates** in the sidebar, then the add button (+). Under **Services**, select **Pass Type ID Certificate**, and choose **Continue**.
5. Pick the identifier you just made, and choose the request from step 1 as the file. Then choose **Continue** and **Download**.
6. Back in Slate, choose the file you downloaded as **Certificate from Apple**, and choose **Link Apple Wallet**.

You don't need a Mac for any of this, and there's no key to export.

The certificate expires. Slate shows the date on the same page. Before then, repeat steps 4 to 6 with a request from Slate, and replace the certificate. If you forget, the button disappears from new tickets, and the codes keep working.

## Google Wallet

1. Open the [Google Pay & Wallet Console](https://pay.google.com/business/console) and sign up with your public business name. Choose **Create a pass** under **Google Wallet API**, then **Build your first pass**, and agree to the terms. Copy the issuer ID, which is a long number.
2. In the [Google Cloud console](https://console.cloud.google.com), choose or make a project. Find the **Google Wallet API** and choose **Enable**.
3. In the same project, create a [service account](https://console.cloud.google.com/iam-admin/serviceaccounts). Give it a name, choose **Done**, and skip the other steps. Copy its email address.
4. Open the service account, then **Keys**, **Add key**, and **Create new key**. Choose **JSON**. Your browser downloads a file. Treat it like a password.
5. Back in the Google Pay & Wallet Console, choose **Users**, then **Invite a user**. Enter the email address of the service account, choose **Developer**, and invite it.
6. In Slate, open **Events**, then **Apple and Google Wallet**. Enter the issuer ID, choose the JSON file, and choose **Link Google Wallet**. Slate checks with Google that the key works.

### Leaving demo mode

A new account at Google starts in demo mode. Tickets then say **[TEST ONLY]**, and only people you added to your account can save them. Add one to your own wallet to try it. When you're happy with it, fill in the **Business Profile** in the Google Pay & Wallet Console, open **Google Wallet API**, and choose **Request publishing access**. Google looks at the request and tells you when it's approved. Customers can't save tickets until then, so do this well before your event.

## Good to know

- A ticket in a wallet doesn't change after someone saves it. If you move or cancel a date, they get an email, but the saved ticket still shows the old time. A canceled ticket is refused at the door either way.
- Slate keeps the keys encrypted in its database. They are in your [backups](backups.md) too, so you need the same `APP_KEY` to use them after restoring.
- **Unlink** removes the keys from Slate. Tickets that people saved already stay in their wallets, and still scan.

## If something doesn't work

| Slate says | What to do |
| --- | --- |
| This certificate was made with another request. | Download the request again from Slate, and make a new certificate with that file. |
| This certificate isn't for passes. | In step 4, select **Pass Type ID Certificate** under **Services**. |
| Google knows the key, but doesn't let it make tickets. | Check that the API is enabled in the same project as the service account, that you invited its email address in step 5, and that the issuer ID is right. It can take a few minutes. |
