package store

import (
	"context"
	"testing"

	"github.com/TZdybel/dogear/internal/ingredient"
)

func TestNameForms(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	if _, err := st.sqlDB.ExecContext(ctx, `
		INSERT INTO recipes (id, title, title_search, language, created_at, updated_at, deleted_at) VALUES (1, 'A', 'a', 'pl', 1, 1, NULL), (2, 'B', 'b', 'pl', 1, 1, 5);
		INSERT INTO ingredient_sections (id, recipe_id, position) VALUES (1, 1, 0), (2, 2, 0);
		INSERT INTO ingredients (section_id, position, amount, amount_max, unit, name, name_after_amount, original_text)
		VALUES (1, 0, 3, NULL, '', 'jajko', 'jajka', ''), (1, 1, 1, 2, '', '', 'cebule', ''), (1, 2, 2, NULL, 'tbsp', '', 'masła', ''),
		       (1, 3, NULL, NULL, '', 'sól', '', ''), (1, 4, 3, NULL, '', 'jajka', '', ''), (2, 0, 2, NULL, '', '', 'banany', '')`); err != nil {
		t.Fatal(err)
	}
	counted, err := st.CountedIngredients(ctx)
	if err != nil || len(counted) != 2 {
		t.Fatalf("counted %+v %v", counted, err)
	}
	for _, c := range counted {
		switch p := c.Parts; p.NameAfterAmount {
		case "jajka":
			if p.Name != "jajko" || *p.Amount != 3 || p.AmountMax != nil {
				t.Errorf("eggs %+v", p)
			}
		case "cebule":
			if *p.Amount != 1 || p.AmountMax == nil || *p.AmountMax != 2 {
				t.Errorf("onions %+v", p)
			}
		default:
			t.Errorf("not counted: %+v", p)
		}
	}

	f := NameForm{NameFormKey: NameFormKey{"pl", "jajko", "one"}, Model: "test"}
	for range 2 { // the second time it has an answer
		if err := st.SaveNameForms(ctx, []NameForm{f}, t0); err != nil {
			t.Fatal(err)
		}
		if all, err := st.NameForms(ctx); err != nil || len(all) != 1 || all[f.NameFormKey] != f {
			t.Errorf("forms %+v %v, want %+v", all, err, f)
		}
		f.Known, f.Forms = true, ingredient.Forms{One: "jajko", Few: "jajka", Many: "jajek", Other: "jajka"}
	}
	if n, err := st.PurgeNameForms(ctx, t0.AddDate(1, 0, 0)); err != nil || n != 0 {
		t.Errorf("forgot %d forms that are known: %v", n, err)
	}
	unknown := NameForm{NameFormKey: NameFormKey{"pl", "cebule", "few"}}
	if err := st.SaveNameForms(ctx, []NameForm{unknown}, t0); err != nil {
		t.Fatal(err)
	}
	if n, err := st.PurgeNameForms(ctx, t0.AddDate(0, 0, 1)); err != nil || n != 1 {
		t.Errorf("forgot %d unknown forms, want 1: %v", n, err)
	}
}
