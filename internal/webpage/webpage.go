// Package webpage finds the recipe in a web page: the data that recipe
// websites add for search engines, and the text people read.
package webpage

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
)

// ErrNoText means that the page holds nothing to read.
var ErrNoText = errors.New("page without text")

// Page is what a page says about a recipe.
type Page struct {
	Title  string
	Author string
	Image  string // address of the picture, or ""
	// Text is the best version for people, and Extra what else there is.
	// Neither alone can be trusted to be complete: some websites leave the
	// amounts out of their recipe data.
	Text, Extra string
}

const maxText = 20_000 // characters

// Read reads a page. at is its address.
func Read(data []byte, contentType, at string) (*Page, error) {
	r, err := charset.NewReader(bytes.NewReader(data), contentType)
	if err != nil {
		return nil, ErrNoText
	}
	doc, err := html.Parse(r)
	if err != nil {
		return nil, ErrNoText
	}
	p := &Page{}
	meta := map[string]string{}
	var fromJSON *recipe
	var scope *html.Node // the element with microdata about a recipe
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.DataAtom {
		case atom.Title:
			if p.Title == "" {
				p.Title = oneLine(textOf(n, false))
			}
		case atom.Meta:
			name := attr(n, "property")
			if name == "" {
				name = attr(n, "name")
			}
			if name != "" && meta[name] == "" {
				meta[name] = oneLine(attr(n, "content"))
			}
		case atom.Script:
			if strings.HasPrefix(strings.ToLower(attr(n, "type")), "application/ld+json") && n.FirstChild != nil && fromJSON == nil {
				fromJSON = fromLD(n.FirstChild.Data)
			}
		}
		if scope == nil && isRecipe(n) {
			scope = n
		}
	}

	best := &recipe{}
	if fromJSON != nil {
		best = fromJSON
	} else if scope != nil {
		best = fromMicrodata(scope)
	}
	p.Title = first(best.name, meta["og:title"], p.Title)
	p.Author = first(best.author, meta["author"])
	p.Image = absolute(at, first(best.image, meta["og:image"], meta["twitter:image"]))

	page := cut(textOf(content(doc, scope), true))
	data2 := cut(best.String())
	if fromJSON != nil && len(best.ingredients) > 0 && len(best.steps) > 0 {
		p.Text, p.Extra = data2, page
	} else {
		p.Text, p.Extra = page, data2
	}
	if p.Text == "" {
		p.Text, p.Extra = p.Extra, ""
	}
	if p.Text == "" {
		return nil, ErrNoText
	}
	return p, nil
}

// content is the part of the page to read.
func content(doc, scope *html.Node) *html.Node {
	if scope != nil && len(textOf(scope, true)) > 400 {
		return scope
	}
	var body, main, article *html.Node
	articles := 0
	for n := range doc.Descendants() {
		switch n.DataAtom {
		case atom.Body:
			body = n
		case atom.Main:
			main = n
		case atom.Article:
			article = n
			articles++
		}
	}
	for _, n := range []*html.Node{article, main} {
		if n != nil && (n == main || articles == 1) && len(textOf(n, true)) > 400 {
			return n
		}
	}
	if body != nil {
		return body
	}
	return doc
}

// ---- Text ----

var skipped = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Template: true, atom.Svg: true, atom.Iframe: true,
	atom.Nav: true, atom.Footer: true, atom.Aside: true, atom.Form: true, atom.Button: true, atom.Select: true, atom.Head: true,
}

var inline = map[atom.Atom]bool{
	atom.A: true, atom.B: true, atom.Strong: true, atom.I: true, atom.Em: true, atom.Span: true, atom.Small: true, atom.Sub: true, atom.Sup: true,
	atom.U: true, atom.Mark: true, atom.Abbr: true, atom.Time: true, atom.Label: true, atom.Font: true, atom.Img: true, atom.Code: true, atom.Wbr: true,
}

// textOf returns the visible text below n, one line per block. With clean,
// menus, forms and the like are left out.
func textOf(n *html.Node, clean bool) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		switch n.Type {
		case html.TextNode:
			b.WriteString(strings.Map(func(r rune) rune {
				if r == '\n' || r == '\r' || r == '\t' {
					return ' '
				}
				return r
			}, n.Data))
			return
		case html.ElementNode:
			if clean && (skipped[n.DataAtom] || attr(n, "aria-hidden") == "true" || hasAttr(n, "hidden")) {
				return
			}
		}
		block := n.Type == html.ElementNode && !inline[n.DataAtom]
		if block {
			b.WriteByte('\n')
		}
		for c := range n.ChildNodes() {
			walk(c)
		}
		if block {
			b.WriteByte('\n')
		}
	}
	walk(n)
	var lines []string
	for l := range strings.Lines(b.String()) {
		if l = oneLine(l); l != "" && (len(lines) == 0 || lines[len(lines)-1] != l) {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func cut(s string) string {
	if r := []rune(s); len(r) > maxText {
		return string(r[:maxText])
	}
	return s
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func hasAttr(n *html.Node, name string) bool {
	for _, a := range n.Attr {
		if a.Key == name {
			return true
		}
	}
	return false
}

func first(all ...string) string {
	for _, s := range all {
		if s != "" {
			return s
		}
	}
	return ""
}

func absolute(base, ref string) string {
	b, err := url.Parse(base)
	if err != nil || ref == "" {
		return ""
	}
	u, err := b.Parse(ref)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return u.String()
}

// ---- Recipe data (schema.org) ----

type recipe struct {
	name, author, image, yield, prep, cook, total, calories string
	ingredients, steps                                      []string
}

// String is the data as text, for people and for the AI.
func (r *recipe) String() string {
	var b strings.Builder
	line := func(name, value string) {
		if value != "" {
			b.WriteString(name + value + "\n")
		}
	}
	line("", r.name)
	line("Yield: ", r.yield)
	line("Preparation time: ", r.prep)
	line("Cooking time: ", r.cook)
	line("Total time: ", r.total)
	line("Calories: ", r.calories)
	for _, i := range r.ingredients {
		line("- ", i)
	}
	for _, s := range r.steps {
		line("", s)
	}
	return strings.TrimSpace(b.String())
}

func isRecipe(n *html.Node) bool {
	for t := range strings.FieldsSeq(attr(n, "itemtype")) {
		if strings.HasSuffix(t, "schema.org/Recipe") {
			return true
		}
	}
	return false
}

// fromMicrodata reads the properties of the recipe itself, not those of
// things inside it, such as questions and answers.
func fromMicrodata(scope *html.Node) *recipe {
	r := &recipe{}
	var walk func(n *html.Node, inside string)
	walk = func(n *html.Node, inside string) {
		for c := range n.ChildNodes() {
			prop, nested := attr(c, "itemprop"), hasAttr(c, "itemscope")
			if inside == "" {
				value := first(attr(c, "content"), attr(c, "datetime"), attr(c, "src"))
				if value == "" && prop != "" {
					value = oneLine(textOf(c, true))
				}
				switch prop {
				case "name":
					r.name = first(r.name, value)
				case "image":
					if !nested {
						r.image = first(r.image, value)
					}
				case "author":
					if !nested {
						r.author = first(r.author, value)
					}
				case "recipeYield":
					r.yield = first(r.yield, value)
				case "prepTime":
					r.prep = first(r.prep, value)
				case "cookTime":
					r.cook = first(r.cook, value)
				case "totalTime":
					r.total = first(r.total, value)
				case "recipeIngredient", "ingredients":
					r.ingredients = append(r.ingredients, value)
				case "recipeInstructions":
					r.steps = append(r.steps, value)
				}
			} else if prop != "" && c.Type == html.ElementNode {
				value := first(attr(c, "content"), oneLine(textOf(c, true)))
				switch inside + "." + prop {
				case "author.name":
					r.author = first(r.author, value)
				case "nutrition.calories":
					r.calories = first(r.calories, value)
				case "image.url", "image.contentUrl":
					r.image = first(r.image, attr(c, "content"), attr(c, "src"), attr(c, "href"))
				}
			}
			switch {
			case nested && inside == "":
				walk(c, first(prop, "other"))
			case prop != "recipeIngredient" && prop != "recipeInstructions":
				walk(c, inside)
			}
		}
	}
	walk(scope, "")
	return r
}

// fromLD looks for a recipe in a block of JSON-LD.
func fromLD(text string) *recipe {
	var v any
	if json.Unmarshal([]byte(text), &v) != nil {
		return nil
	}
	o := findRecipe(v, 0)
	if o == nil {
		return nil
	}
	r := &recipe{
		name: ldText(o["name"]), yield: ldText(o["recipeYield"]), prep: ldText(o["prepTime"]), cook: ldText(o["cookTime"]),
		total: ldText(o["totalTime"]), author: ldText(o["author"]), image: ldImage(o["image"]), ingredients: ldList(o["recipeIngredient"], 0),
		steps: ldList(o["recipeInstructions"], 0),
	}
	if n, ok := o["nutrition"].(map[string]any); ok {
		r.calories = ldText(n["calories"])
	}
	return r
}

const maxDepth = 8 // of nested data

func findRecipe(v any, depth int) map[string]any {
	if depth > maxDepth {
		return nil
	}
	switch v := v.(type) {
	case []any:
		for _, item := range v {
			if o := findRecipe(item, depth+1); o != nil {
				return o
			}
		}
	case map[string]any:
		types, _ := v["@type"].([]any)
		for _, t := range append(types, v["@type"]) {
			if t == "Recipe" {
				return v
			}
		}
		for _, key := range []string{"@graph", "mainEntity", "mainEntityOfPage"} {
			if o := findRecipe(v[key], depth+1); o != nil {
				return o
			}
		}
	}
	return nil
}

// ldText reads a value that can be text, a number, a thing with a name or a
// list of these.
func ldText(v any) string {
	switch v := v.(type) {
	case string:
		// Some websites put HTML into it.
		if doc, err := html.Parse(strings.NewReader(html.UnescapeString(v))); err == nil {
			return oneLine(textOf(doc, false))
		}
	case float64:
		b, _ := json.Marshal(v)
		return string(b)
	case []any:
		if len(v) > 0 {
			return ldText(v[0])
		}
	case map[string]any:
		return ldText(v["name"])
	}
	return ""
}

func ldImage(v any) string {
	switch v := v.(type) {
	case string:
		return strings.TrimSpace(v)
	case []any:
		if len(v) > 0 {
			return ldImage(v[0])
		}
	case map[string]any:
		return ldImage(v["url"])
	}
	return ""
}

// ldList reads ingredients or steps, which can be one text, texts, steps or
// sections of steps.
func ldList(v any, depth int) []string {
	if depth > maxDepth {
		return nil
	}
	switch v := v.(type) {
	case string:
		if s := ldText(v); s != "" {
			return []string{s}
		}
	case []any:
		var out []string
		for _, item := range v {
			out = append(out, ldList(item, depth+1)...)
		}
		return out
	case map[string]any:
		if items, ok := v["itemListElement"]; ok {
			var out []string
			if name := ldText(v["name"]); name != "" {
				out = append(out, name+":")
			}
			return append(out, ldList(items, depth+1)...)
		}
		return ldList(first(ldText(v["text"]), ldText(v["name"])), depth+1)
	}
	return nil
}
