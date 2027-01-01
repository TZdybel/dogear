# Gemini: the AI that reads recipes

Dogear sends texts, videos and photos to Google's Gemini, which finds the recipe in them.
For that it needs an **API key**, which you make yourself. The free tier is enough
for usual use at home. Without a key, everything else works: links are saved, and
you write recipes by hand.

- [Why only Gemini](#why-only-gemini)
- [Get a key](#get-a-key)
- [Give it to Dogear](#give-it-to-dogear)
- [Limits of the free tier](#limits-of-the-free-tier)
- [What the paid tier costs](#what-the-paid-tier-costs)
- [What is sent to Google](#what-is-sent-to-google)

## Why only Gemini

In many posts the recipe is only in the video: someone says the amounts, or they
appear on the screen for a moment. So the AI has to watch a whole video with its
sound. When this was decided in December 2026, Gemini was the only service known
to do that. With another one, Dogear could read only texts, and many recipes would
stay incomplete.

Only the model `gemini-3.5-flash-lite` is tested. You can choose another Gemini
model under *Settings* → *Imports*.

## Get a key

1. Sign in to [Google AI Studio](https://aistudio.google.com/apikey) with a Google
   account.
2. For a new account, Google makes a project and a key by itself. Otherwise choose
   *Create API key*, in a project of its own for Dogear.
3. Leave the project **without billing**. Then nothing can be charged: when the
   free limit is reached, imports wait.
4. Copy the key and keep it secret. If Google asks you to verify the project, you
   need a phone for it:
   [how that works](https://aistudio.google.com/docs/verification).

More about keys is in
[Google's documentation](https://aistudio.google.com/docs/api-key).

## Give it to Dogear

- **In a container:** set `DOGEAR_GEMINI_API_KEY` in `compose.yaml`, or name a file
  that holds the key in `DOGEAR_GEMINI_API_KEY_FILE`. Then run
  `docker compose up -d`.
- **In Home Assistant:** put it into `gemini_api_key` on the app's *Configuration*
  tab, save and restart the app.

*Settings* → *Imports* then no longer says that links are only saved. A new key can
take a minute to work.

## Limits of the free tier

Google limits the requests per minute and per day, for each project. The day starts
at midnight in California.

Google doesn't publish the numbers for this model (checked on 2026-12-22). See
yours in [Google AI Studio](https://aistudio.google.com/rate-limit), and how limits
work in [Google's documentation](https://aistudio.google.com/docs/rate-limits).

An import needs one request to read the text, and one more if the video has to be
watched or if the text has to be copied from photos first.
Pages of printed books can take one or two more. Now and then Dogear also asks about ingredients that it doesn't know, many
of them in one request. When a limit is reached, imports wait and go on by
themselves.

## What the paid tier costs

You don't need it. If you turn on billing anyway, for higher limits, expect about
these costs with `gemini-3.5-flash-lite`:

| Import | Estimated cost |
|---|---|
| A post with a video of 1 minute | 1.5 US cents |
| A post with a video of 3 minutes | 2 US cents |
| A web page, a text or a photo | 0.7 US cents |

So 100 posts with short videos cost about $1.50. Most of that is for the recipe that
the AI writes, not for the video.

This is an **estimate** of 2026-12-22 from
[Google's prices](https://aistudio.google.com/docs/pricing) of that day: $0.30 for a
million tokens that are sent and $2.50 for a million that come back. A minute of
video counts as about 6,000 tokens. Long recipes cost more.

## What is sent to Google

- **The text** of the post, the page or what you pasted.
- **The whole video**, if the text is not the whole recipe or if you upload one.
  Dogear deletes Google's copy after the import. If that fails, Google does after
  two days.
- **The photos** of a recipe that you import, without their location. They go along with the
  question, so no file of them stays at Google to be deleted.
- **Names of ingredients** whose calories or weight Dogear's own table of foods lacks,
  to estimate calories. They come from all recipes, also those written by hand. With
  each name goes its unit, such as "slice", but not the amount or the recipe.
- **Names of ingredients that are counted**, such as eggs, to learn how they change
  with the number when a recipe is scaled.

Nothing else of your saved recipes is sent. On the free tier Google may use all of
this to improve its products. Don't paste or upload anything private.
