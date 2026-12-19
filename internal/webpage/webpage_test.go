package webpage

import (
	"strings"
	"testing"
)

func read(t *testing.T, page string) *Page {
	t.Helper()
	p, err := Read([]byte(page), "text/html; charset=utf-8", "https://e.com/przepis/zupa")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func has(t *testing.T, where, text string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(text, w) {
			t.Errorf("%s lacks %q:\n%s", where, w, text)
		}
	}
}

func TestJSONLD(t *testing.T) {
	p := read(t, `<title>Zupa | Blog</title><meta property="og:image" content="/og.jpg">
<script type="application/ld+json">{"broken":</script>
<script type="application/ld+json">{"@context":"https://schema.org","@graph":[{"@type":"WebPage","name":"x"},{"@type":["Recipe","NewsArticle"],
"name":"Zupa &amp; krem","author":[{"@type":"Person","name":"Ola"}],"image":["https://e.com/a.jpg"],"recipeYield":["4","4 porcje"],"prepTime":"PT15M","cookTime":"PT1H",
"nutrition":{"calories":"250 kcal"},"recipeIngredient":["2 ziemniaki","<b>1 l</b> wody"],
"recipeInstructions":[{"@type":"HowToSection","name":"Zupa","itemListElement":[{"@type":"HowToStep","text":"Obierz."},{"@type":"HowToStep","name":"Gotuj."}]},"Zmiksuj."]}]}</script>
<body><nav>Menu</nav><p>Moja babcia…</p><script>alert(1)</script></body>`)
	if p.Title != "Zupa & krem" || p.Author != "Ola" || p.Image != "https://e.com/a.jpg" {
		t.Errorf("%+v", p)
	}
	has(t, "text", p.Text, "- 2 ziemniaki", "- 1 l wody", "Zupa:\nObierz.\nGotuj.\nZmiksuj.", "PT15M", "250 kcal", "Yield: 4")
	has(t, "extra", p.Extra, "Moja babcia")
	if strings.Contains(p.Text+p.Extra, "alert") || strings.Contains(p.Text+p.Extra, "Menu") {
		t.Error("scripts or menus are part of the text")
	}
}

// TestMicrodataWithoutAmounts is built like a real page whose recipe data
// names the ingredients without their amounts: the text has to come first.
func TestMicrodataWithoutAmounts(t *testing.T) {
	filler := strings.Repeat("<p>Opowieść o pierogach.</p><p>I o babci.</p>", 20)
	p := read(t, `<title>Pierogi</title><body><div>Reklama</div><div itemscope itemtype="https://schema.org/Recipe"><h1 itemprop="name">Pierogi</h1>
<img itemprop="image" src="/p.jpg"><span itemprop="author" itemscope itemtype="https://schema.org/Person"><span itemprop="name">Ania</span></span>
<time itemprop="prepTime" datetime="PT60M">1 h</time>`+filler+`
<ul><li><span itemprop="recipeIngredient">mąka pszenna</span> <span>640 g</span></li><li><span itemprop="recipeIngredient">masło</span> <span>2 łyżki</span></li></ul>
<div itemprop="recipeInstructions"><p>Zagnieć.</p><p>Gotuj.</p></div>
<div itemscope itemprop="mainEntity" itemtype="https://schema.org/Question"><h3 itemprop="name">Czy można zamrozić?</h3></div></div></body>`)
	if p.Title != "Pierogi" || p.Author != "Ania" || p.Image != "https://e.com/p.jpg" {
		t.Errorf("%+v", p)
	}
	has(t, "text", p.Text, "mąka pszenna 640 g", "masło 2 łyżki", "Zagnieć.\nGotuj.")
	has(t, "extra", p.Extra, "- mąka pszenna\n", "PT60M")
	if strings.Contains(p.Text, "Reklama") {
		t.Error("text from outside the recipe")
	}
}

func TestPlainPage(t *testing.T) {
	p := read(t, `<title>Ciasto</title><body><header>Blog</header><main><h1>Ciasto</h1><p>200&nbsp;g mąki<br>2 jajka</p>`+strings.Repeat("<p>Piecz.</p><p>Studź.</p>", 60)+`</main><footer>RODO</footer></body>`)
	has(t, "text", p.Text, "200 g mąki\n2 jajka")
	if strings.Contains(p.Text, "RODO") || p.Extra != "" || p.Image != "" {
		t.Errorf("%+v", p)
	}
	// An old page in another encoding.
	old, err := Read([]byte("<meta charset=iso-8859-2><p>\xbfurek"), "text/html", "https://e.com")
	if err != nil || old.Text != "żurek" {
		t.Errorf("%+v %v", old, err)
	}
	for _, empty := range []string{"", "<html><body></body></html>", "<script>x</script>"} {
		if _, err := Read([]byte(empty), "text/html", "https://e.com"); err == nil {
			t.Errorf("%q has text", empty)
		}
	}
	if p := read(t, `<p>x</p><meta property="og:image" content="javascript:alert(1)">`); p.Image != "" {
		t.Errorf("picture address %q", p.Image)
	}
}

func FuzzRead(f *testing.F) {
	f.Add([]byte(`<div itemscope itemtype="http://schema.org/Recipe"><p itemprop="recipeIngredient">a</p></div>`))
	f.Add([]byte(`<script type="application/ld+json">[{"@type":"Recipe","recipeInstructions":[[["x"]]]}]</script>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if p, err := Read(data, "text/html", "https://e.com"); err == nil && p.Text == "" {
			t.Error("no text and no error")
		}
	})
}
