// Made-up recipes that are imported in several tests.
import { answer, ingredient } from "./gemini.ts";

/** A text with the whole recipe, and what the AI reads in it. */
export const soup = {
  text: "Tomato soup for 2 people\n\nYou need 500 g tomatoes and 1 onion.\n\nCook everything for 20 minutes. Blend it well and serve it with bread.",
  answer: answer("Tomato soup", [ingredient("500 g tomatoes", 500, "g", "tomatoes"), ingredient("1 onion", 1, "piece", "onion")],
    ["Cook everything for 20 minutes.", "Blend it well and serve it with bread."], { servings: 2, cook_minutes: 20, categories: ["soup"] }),
};

/** A post whose description lacks the steps and one amount. The video has them. */
export const pasta = {
  text: "Easy garlic pasta 🍝 You need 200 g pasta and butter. Watch how I make it!",
  answer: answer("Garlic pasta", [ingredient("200 g pasta", 200, "g", "pasta"), ingredient("butter", 30, "g", "butter", { amount_source: "guessed" })], [], { missing: [{ what: "steps", where: "" }] }),
  watched: answer("Garlic pasta", [
    ingredient("200 g pasta", 200, "g", "pasta", { same_as: 1 }),
    ingredient("butter", 50, "g", "butter", { same_as: 2, amount_source: "stated_video", quote: "fifty grams of butter" }),
    ingredient("garlic", 3, "clove", "garlic", { amount_source: "guessed" }),
  ], [{ text: "Cook the pasta for 9 minutes.", source: "stated_video" }, { text: "Mix it with the butter and the garlic.", source: "stated_video" }]),
};

export const post = { tiktok: "https://www.tiktok.com/@cook/video/7300000000000000001", instagram: "https://www.instagram.com/p/CxYz12345/" };

/** A post that an older version read, and that waits for its video. */
export const waiting = (n: number) => ({
  id: n, source_url: `https://www.tiktok.com/@cook/video/730000000000000000${n}`, page_url: `https://www.tiktok.com/@cook/video/730000000000000000${n}`,
  status: "needs_video", stage: "watch", title: `Pasta ${n}`, original_text: `Pasta number ${n} with 200 g pasta`, created_at: `2026-01-0${n}T10:00:00Z`, missing: ["steps"],
  draft: { title: `Pasta ${n}`, language: "en", categories: [], steps: [], sections: [{ name: "", ingredients: [{ text: "200 g pasta", amount: 200, unit: "g", name: "pasta", name_after_amount: "pasta", remark: "", original_text: "200 g pasta", amount_source: "stated" }] }] },
});
