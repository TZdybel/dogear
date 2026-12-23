package draft

import (
	"encoding/json"
	"testing"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/store"
)

// FuzzAnswer: no text and no answer of the AI stops Dogear, and every ingredient
// of a draft can be stored.
func FuzzAnswer(f *testing.F) {
	f.Add("2 cups flour (240 g), 1 stick butter\nBake at 350F for half an hour.", `{"has_recipe":true,"title":"Cake","servings":4,"cook_minutes":30,"sections":[{"name":"Dough","ingredients":[
		{"original":"2 cups flour","name":"flour","amount":2,"unit":"cup_us","name_after_amount":"flour","remark":"240 g","cup_grams":120,"amount_source":"stated_text"},
		{"original":"1 stick butter","name":"butter","amount":1,"unit":"piece","name_after_amount":"butter","amount_source":"stated_video","quote":"a stick of butter","same_as":1}]}],
		"steps":[{"text":"Bake at 350F for half an hour.","source":"stated_video"}],"missing":[{"what":"time","where":"baking"}]}`)
	f.Add("łyżka soli i 1-2 cebule", `{"has_recipe":true,"title":"Zupa","sections":[{"ingredients":[
		{"original":"łyżka soli","name":"sól","unit":"tbsp","name_after_amount":"soli","remark":"czubata, 20 g","optional":true,"amount_source":"stated_text"},
		{"original":"1-2 cebule","name":"cebula","amount":1,"amount_max":2,"unit":"piece","name_after_amount":"cebule","amount_source":"guessed"}]}]}`)
	f.Fuzz(func(t *testing.T, source, answer string) {
		var a ai.Answer
		if len(source) > 5000 || json.Unmarshal([]byte(answer), &a) != nil {
			return
		}
		for _, code := range lang.Codes() {
			words := lang.Get(code)
			read, _ := Build(&a, source, words)
			read.Number()
			watched, _ := Watched(read, &a, source, words)
			for _, d := range []*store.Draft{read, watched} {
				Written(d, words)
				if _, err := json.Marshal(d); err != nil {
					t.Error(err)
				}
				for _, sec := range d.Recipe.Sections {
					for _, i := range sec.Ingredients {
						if i.Name == "" && i.NameAfterAmount == "" || i.Amount == nil && i.AmountMax != nil {
							t.Errorf("can't be stored: %+v", i)
						}
					}
				}
			}
		}
	})
}
