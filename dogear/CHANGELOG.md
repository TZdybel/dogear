# Changelog

## 0.3.0

Make a Home Assistant backup before updating. Going back to 0.2.0 means
restoring that backup.

- **Share a link, get a recipe draft in Polish.** Works with TikTok and
  Instagram posts whose description holds the whole recipe, with recipe
  websites, and with pasted text in any language.
- **New setting:** `gemini_api_key`. Without it, links are only saved as before.
  Create the key in a Google project without billing.
- Drafts wait under **To review** and are not in the cookbook until you save
  them. The original text is one tap away.
- Amounts that are not in the source are marked as guessed, in the draft and on
  the recipe page, until you change or confirm them.
- Dogear can't watch videos yet. Posts whose description is not a whole recipe
  wait; *Paste text* lets you add what is missing.
- When a platform or the AI is busy, Dogear tries again by itself and says when.
- **+** now offers to paste a link or text, or to write by hand.
- Entries under **To review** can be removed, with undo.
- Links saved with earlier versions are kept. Tap *Import* to import one.

## 0.2.0

Make a Home Assistant backup before updating. Going back to 0.1.0 means
restoring that backup.

- **A cookbook you fill by hand:** recipes with a picture, categories,
  ingredients in sections, steps, servings and times. Only the name is
  required.
- Type ingredients one per line, such as "2 tbsp butter", or paste a whole
  list. Dogear stores amount, unit and name separately.
- Take a photo or pick one, then move and zoom it until it sits well on the
  plate.
- Search by any part of the name, also without Polish letters, and filter by
  category and rating.
- Rate a recipe from 0 to 10. The rating is on the recipe's folded corner.
- Notes, editable on the recipe page.
- Deleted recipes stay in the trash for 30 days.
- Shared links are now under **To review**. Links saved with 0.1.0 are kept.
- New look and a new icon. Light and dark follow the phone and can be changed.
  Phones that have Dogear installed keep the old icon until it is installed
  again.
- "Keep screen on" moved to the recipe page.
- Forms also work when Dogear is opened over plain HTTP.

## 0.1.0

- First version: installable on Android, appears in the share menu, and keeps
  a shared list of links.
- Trusted HTTPS certificate from Let's Encrypt through the Cloudflare DNS
  check, built in.
- Rejects requests from other websites and for other host names.
- "Keep screen on" switch.
- English and Polish interface.
