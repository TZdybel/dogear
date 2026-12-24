# Sharing from an iPhone

On an iPhone, a website can't add itself to the share menu, so Dogear can't be there
by itself as it is on Android. A small **Shortcut** in Apple's Shortcuts app does it
instead: tap **Share**, pick **Dogear**, and read whether the link was saved. It
should work without [HTTPS](https.md) too.

> **Nobody has tried this on an iPhone yet.** The steps come from Apple's guides and
> from the Shortcuts app on a Mac, so some buttons may have another name or place.
> Please tell in [Discussions](https://github.com/TZdybel/dogear/discussions) what
> works and what doesn't.

- [Before you start](#before-you-start)
- [Get the Shortcut](#get-the-shortcut)
- [Build it by hand](#build-it-by-hand)
- [Share a link](#share-a-link)
- [Add Dogear to the Home Screen](#add-dogear-to-the-home-screen)
- [Access to the local network](#access-to-the-local-network)
- [When it doesn't work](#when-it-doesnt-work)

## Before you start

- The iPhone has to be in your home network, or connected to it through
  [Tailscale](https.md#tailscale). Don't share to Dogear in other networks: the link
  could go to a stranger's device that has the same address there.
- **Open Dogear in Safari.** The address that works there is the one for the Shortcut,
  with its port if it has one:

  | | Such as |
  |---|---|
  | With HTTPS | `https://dogear.example.com` |
  | Without | `http://192.168.1.10:8080` |

- Without HTTPS, if that address is a name such as `homeassistant.local` and the
  Shortcut can't reach it, try the IP address.

## Get the Shortcut

There is no ready-made one yet. Building it takes about five minutes.

## Build it by hand

Open Apple's **Shortcuts** app and make a new shortcut with the name `Dogear`. This is
the name in the share menu. Then:

1. **Let other apps share to it.** While the shortcut is open for editing, tap the
   *Details* icon, turn on *Show in Share Sheet* and tap *Done*. A first action appears,
   which says what the shortcut takes. It may read *Receive … from Share Sheet*.
   - Leave only the types **URLs** and **Text** on. Dogear takes no pictures or videos
     this way.
   - *If there's no input:* choose *Stop and Respond*, if it is offered, and write
     `Share a link to Dogear.`
2. **The address.** Add the action **Text** and type Dogear's address into it, exactly
   as in Safari, but without a slash at the end: `http://192.168.1.10:8080`
3. **Send the link.** Add the action **Get Contents of URL**.
   - The address in it consists of two parts: the variable *Text* from step 2, and
     `/share` right behind it. The field then shows *Text* as a coloured word, followed
     by `/share`.
   - Tap *Show More*. Set *Method* to **POST** and *Request Body* to **Form**.
   - Add two fields of the type *Text* to the form:

     | Name | Value |
     |---|---|
     | `text` | the variable *Shortcut Input*, picked from the variables and not typed |
     | `answer` | `text` |

4. **Show the answer.** Add the action **Show Content**, called *Show Result* before
   iOS 26, with the variable *Contents of URL*.

The field `answer` makes Dogear answer with one sentence instead of a whole page.

## Share a link

In TikTok, Instagram, Safari or another app, tap **Share**, scroll down and tap
**Dogear**. Some apps may show it only after *More* or a similar button. The first
time, iOS may ask whether the Shortcut may connect to Dogear's address: allow it.

Then you see one of these:

| Answer | Meaning |
|---|---|
| "Saved. You will find it in Dogear under “To review”." | The link is new. |
| "This link is already in Dogear, under “To review”." | The link was here before. It waits there, without a recipe in the cookbook. |
| "The recipe from this link is already in your cookbook in Dogear." | Nothing to do. |
| "The recipe from this link is in the trash in Dogear. You can restore it there." | Someone deleted the recipe. |
| "There is no link in what was shared." | Nothing was saved. See [below](#when-it-doesnt-work). |

The Shortcut only saves the link. The import runs in Dogear, and the draft waits under
**To review** until someone checks and saves it. The answers are in the language that is
set in Dogear.

You can also share a text that you marked. If it has no link in it and is long enough to
be a recipe, Dogear makes a draft from it. That needs a [Gemini key](gemini.md).

## Add Dogear to the Home Screen

This gives Dogear an icon that opens it like an app. Sharing goes through the Shortcut
and doesn't need it.

1. Open Dogear in Safari and tap **Share**. The button may be in the menu of the page.
2. Choose **Add to Home Screen**. If it isn't there, look for *Edit Actions* at the end
   of the list.
3. Turn on **Open as Web App** and tap **Add**.

If Dogear's address changes later, change it in the Shortcut, and add the icon again.

## Access to the local network

iOS lets an app reach devices at home only if you allow it. If you once chose not to,
open the iPhone's *Settings* → *Privacy & Security* → *Local Network* and look for
*Shortcuts* there. It should be on.

## When it doesn't work

| What you see | What to do |
|---|---|
| Dogear isn't in the share menu | Check that *Show in Share Sheet* is on. The shortcut may also be hidden: look for *Edit Actions* at the end of the list. If it is there in other apps, this app doesn't hand over a link: copy the link and paste it in Dogear under **+**. |
| Nothing happens, or the server can't be reached | Check the Wi-Fi or Tailscale, the [access to the local network](#access-to-the-local-network), and whether the same address opens in Safari. Without HTTPS, try the IP address instead of a name. |
| "There is no link in what was shared." | The field must be called `text`, and its value must be the variable *Shortcut Input*, not these words typed by hand. If that is right, the app gave no link: copy it and paste it in Dogear under **+**. |
| The text of a whole page instead of a sentence | The field `answer` is missing or misspelled, or its value isn't `text`. The link was probably saved: look under **To review**. |
| "There is no such page", "Method Not Allowed" or an empty answer | Check that *Method* is **POST**. Then check the address in the Shortcut: with HTTPS it must begin with `https://`, and nothing may follow `/share`, not even a slash. |
| "Wrong address. Open Dogear at its own address." or "Dogear has no domain yet, …" | Use exactly the address that opens Dogear in Safari. |
| A warning about the certificate | The certificate must be a trusted one. See [HTTPS](https.md). |

Still stuck? Ask in [Discussions](https://github.com/TZdybel/dogear/discussions).
