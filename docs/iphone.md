# Dogear on an iPhone

1. [Put Dogear on the Home Screen](#put-dogear-on-the-home-screen). It opens like an app
   then, with everything that Dogear can do. This takes a minute.
2. [Add Dogear to the share menu](#add-dogear-to-the-share-menu), if you like. On Android
   this comes with the app. Apple doesn't let websites do that, so you build a small
   **Shortcut** once, in about five minutes.

Both should work without [HTTPS](https.md) too. Without the Shortcut, copy a link and
paste it in Dogear under **+**.

> **Nobody has tried this on an iPhone yet.** The Shortcut was tried on a Mac, and the
> steps come from Apple's guides, so some buttons may have another name or place. Please
> tell in [Discussions](https://github.com/TZdybel/dogear/discussions) what works and what
> doesn't.

- [Before you start](#before-you-start)
- [Put Dogear on the Home Screen](#put-dogear-on-the-home-screen)
- [Add Dogear to the share menu](#add-dogear-to-the-share-menu)
- [Share a link](#share-a-link)
- [Access to the local network](#access-to-the-local-network)
- [When it doesn't work](#when-it-doesnt-work)

## Before you start

- The iPhone has to be in your home network, or connected to it through
  [Tailscale](https.md#tailscale). Don't share to Dogear in other networks: the link
  could go to a stranger's device that has the same address there.
- **Open Dogear in Safari.** You need the address that works there, with its port if it
  has one:

  | | Such as |
  |---|---|
  | With HTTPS | `https://dogear.example.com` |
  | Without | `http://192.168.1.10:8080` |

## Put Dogear on the Home Screen

1. Open Dogear in Safari.
2. Tap the **Share** button. If you don't see one, open the menu of the page and choose
   *Share* there.
3. Scroll down and tap **Add to Home Screen**. If it isn't there, tap *Edit Actions* at the
   end of the list and add it.
4. Turn on **Open as Web App**, if you are asked.
5. Tap **Add**.

Dogear has an icon now and opens without Safari's bars. If its address changes later,
delete the icon and add it again.

## Add Dogear to the share menu

You build a Shortcut with four actions, in Apple's **Shortcuts** app. If it isn't on your
iPhone, get it from the App Store.

**Make a new shortcut**

1. Open **Shortcuts** and tap the **+** button. An empty shortcut opens.
2. Tap its name, *New Shortcut*, then *Rename*, and type `Dogear`. This is the name in the
   share menu.

**Action 1: what it takes from other apps**

3. Tap the icon for the details of the shortcut, turn on **Show in Share Sheet** and tap
   *Done*. The first action appears, such as *Receive Any input from Share Sheet*.
4. Tap the word *Any* in it. Tap *Clear*, turn on only **URLs** and **Text**, and tap
   *Done*.
5. In the same action, choose what happens if there is no input: **Stop and Respond**. As
   the response, type `Share a link to Dogear.`

**Action 2: Dogear's address**

6. Tap the search field for actions, look for **Text** and tap it.
7. Type Dogear's address into the field, exactly as in Safari, but without a slash at the
   end: `http://192.168.1.10:8080`

**Action 3: send the link**

8. Look for the action **Get Contents of URL** and add it.
9. The address in it must be the text from action 2. If it isn't there by itself, tap the
   field, choose *Select Variable* above the keyboard, and tap the blue *Text* below the
   second action. The field shows *Text* as a coloured word then.
10. Tap **Show More** in this action. Set the method to **POST** and *Request Body* to
    **Form**.
11. Add a field of the type *Text*. Its name is `text`. As its value, tap **Shortcut Input**
    in the bar above the keyboard. You may have to swipe the bar to the left. Don't type
    these words.
12. Add a second field of the type *Text*. Its name is `answer`, and its value is `text`,
    this time typed.

**Action 4: show the answer**

13. Look for the action **Show Content** and add it. Before iOS 26 it is called *Show
    Result*. What it shows must be *Contents of URL*, from action 3. If it isn't there by
    itself, choose it as in step 9.
14. Tap *Done*.

This is what you have in the end:

| Action | Set to |
|---|---|
| Receive … from Share Sheet | *URLs* and *Text*. If there is no input: *Stop and Respond* |
| Text | Dogear's address, such as `http://192.168.1.10:8080` |
| Get Contents of URL | The address: *Text*. Method: *POST*. Request Body: *Form*, with `text` = *Shortcut Input* and `answer` = `text` |
| Show Content | *Contents of URL* |

If Dogear's address changes later, change it in action 2.

## Share a link

Try it with a page in Safari first: tap **Share**, scroll down and tap **Dogear**. Then try
TikTok, Instagram or another app. Some may show it only after *More* or a similar button.
The first time, iOS may ask whether the Shortcut may connect to Dogear's address: allow it.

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
| A whole page, or its text, instead of a sentence | Check that the method is **POST**: otherwise nothing is saved. If it is, the field `answer` is missing or misspelled, or its value isn't `text`. Then the link was probably saved: look under **To review**. |
| "There is no such page", "Method Not Allowed" or an empty answer | Check the address in the Shortcut: it must be exactly the one that opens Dogear in Safari, and with HTTPS begin with `https://`. |
| "Wrong address. Open Dogear at its own address." or "Dogear has no domain yet, …" | Use exactly the address that opens Dogear in Safari. |
| A warning about the certificate | The certificate must be a trusted one. See [HTTPS](https.md). |

Still stuck? Ask in [Discussions](https://github.com/TZdybel/dogear/discussions).
