package otherapps

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

const (
	paprika       = "paprika"
	paprikaEnding = ".paprikarecipe"
)

// Limits for Paprika. Its pictures are inside the recipes, and one can have many of
// them. They are variables so that tests are quick.
var (
	maxPaprikaFile   int64 = 256 << 20 // one recipe with its pictures
	maxPaprikaFiles  int64 = 2 << 30
	maxPaprikaRecipe       = 2 << 20 // one without them
	maxPaprikaText         = 64 << 20
)

func isPaprika(name string) bool {
	return len(name) >= len(paprikaEnding) && strings.EqualFold(name[len(name)-len(paprikaEnding):], paprikaEnding)
}

// readPaprika reads an export: a ZIP with a file for each recipe, which is JSON
// packed with gzip.
func readPaprika(ctx context.Context, files []entry) (*Export, error) {
	files = slices.DeleteFunc(slices.Clone(files), func(f entry) bool { return !isPaprika(f.name) })
	packed, unpacked, text := maxPaprikaFiles, maxPaprikaFiles, maxPaprikaText
	return newExport(paprika).each(ctx, files, func(f entry) (*reading, bool, error) {
		in, err := openPaprika(f, &packed, &unpacked)
		if err != nil {
			return nil, false, err
		}
		defer func() { _ = in.Close() }()
		data, err := in.withoutPhotos()
		if text -= len(data); text < 0 {
			err = fmt.Errorf("%w: more than %d bytes of recipes", ErrTooMuch, maxPaprikaText)
		}
		if err != nil {
			return nil, false, err
		}
		o, err := decode(data)
		if err != nil {
			return nil, false, err
		}
		_, hasName := o["name"]
		_, hasLines := o["ingredients"]
		m := paprikaReading{newReading(o, f.name)}
		err = m.read()
		if n := m.photo(); n > 0 {
			m.recipe.Picture = func() (io.ReadCloser, error) { return openPhoto(f, n) }
		}
		return &m.reading, hasName && hasLines, err
	})
}

// ---- The fields ----

type paprikaReading struct{ reading }

func (m *paprikaReading) read() error {
	r := m.recipe
	if err := m.title(); err != nil {
		return err
	}
	ingredients, err := m.strictText("ingredients")
	if err != nil {
		return err
	}
	directions, err := m.strictText("directions")
	if err != nil {
		return err
	}
	r.Sections, r.Steps = sectionsOf(linesOf(ingredients)), stepsOf(linesOf(directions))
	r.Description = m.text(m.object, "description", "")
	r.Notes = m.text(m.object, "notes", Notes)
	m.yield("servings")
	r.Prep = m.time("prep_time", PrepTime)
	r.Cook = m.time("cook_time", CookTime)
	m.fact(TotalTime, m.text(m.object, "total_time", TotalTime))
	m.rating("rating")
	r.Labels = m.names("categories", Labels)
	source := m.text(m.object, "source", Source) // a name, if there is a link too
	if r.Source = m.text(m.object, "source_url", Source); r.Source == "" {
		r.Source = source
	} else if source != r.Source {
		m.fact(Source, source)
	}
	r.Created = m.date("created")
	nutrition := m.text(m.object, "nutritional_info", Nutrition)
	m.fact(Nutrition, nutrition)
	if len(nutrition) <= 200 && !strings.ContainsAny(nutrition, "\r\n") {
		r.Calories = nutrition
	}
	m.fact(Difficulty, m.text(m.object, "difficulty", Difficulty))
	m.unknown(func(field string) bool { return slices.Contains(paprikaFields, field) })
	return nil
}

// paprikaFields are all fields that are read, or left out on purpose.
var paprikaFields = strings.Fields(`name ingredients directions description notes servings prep_time cook_time total_time rating categories source source_url
	created nutritional_info difficulty photos photo_data uid hash photo photo_hash photo_large image_url`)

// strictText reads a text that Paprika always writes, also if it is empty. Without
// it the format is another one.
func (m *paprikaReading) strictText(field string) (string, error) {
	v, ok := m.object[field]
	text, isText := v.(string)
	if !ok || v != nil && !isText {
		return "", fmt.Errorf("%s is missing or not a text", field)
	}
	return text, nil
}

func (m *paprikaReading) time(field string, kind Kind) int {
	text := m.text(m.object, field, kind)
	if text == "" {
		return 0
	}
	m.fact(kind, text)
	n, known := minutes(text)
	return m.timeOf(field, n, known)
}

// photo chooses the picture for the cover and returns its number in the file, or 0.
// photo_data is only a small square of it.
func (m *paprikaReading) photo() int {
	large, first := 0, 0
	for _, v := range m.list(m.object, "photos", "") {
		o, ok := v.(object)
		if !ok && !blank(v) {
			m.lost["photos"] = true
		}
		n := m.photoNumber(o, "photos.data")
		if first == 0 {
			first = n
		}
		if name, _ := o["filename"].(string); large == 0 && name != "" && name == m.object["photo_large"] {
			large = n
		}
	}
	for _, n := range []int{large, first, m.photoNumber(m.object, "photo_data")} {
		if n > 0 {
			return n
		}
	}
	return 0
}

// photoNumber reads what withoutPhotos has put in the place of a picture.
func (m *paprikaReading) photoNumber(o object, name string) int {
	v := o[name[strings.LastIndex(name, ".")+1:]]
	text, ok := v.(string)
	if !ok && v != nil {
		m.lost[name] = true
	}
	n, _ := strconv.Atoi(text)
	return n
}

// ---- Pictures inside the JSON ----

// paprikaFile is the unpacked JSON of a recipe. It goes through it once and stops
// at each picture, so that no picture has to be in memory.
type paprikaFile struct {
	jsonTexts
	close  func() error
	text   []byte // the JSON so far without the pictures
	depth  int
	levels [4]struct { // the first ones, from 1
		isObject bool
		key      string // of the value that is read
	}
	keyNext bool // the next text is a key
}

var errDamagedPhoto = errors.New("a damaged picture")

// openPaprika counts what comes out of the ZIP and what comes out of gzip, because
// each can be packed very small.
func openPaprika(f entry, packed, unpacked *int64) (*paprikaFile, error) {
	in, err := f.open()
	if err != nil {
		return nil, err
	}
	limit := func(in io.Reader, all *int64) io.Reader {
		one := maxPaprikaFile
		return limited{limited{in, &one, errTooLarge}, all, fmt.Errorf("%w: more than %d bytes of recipe files", ErrTooMuch, maxPaprikaFiles)}
	}
	z, err := gzip.NewReader(limit(in, packed))
	if err != nil {
		_ = in.Close()
		return nil, fmt.Errorf("not gzip: %w", err)
	}
	return &paprikaFile{jsonTexts: jsonTexts{in: bufio.NewReaderSize(limit(z, unpacked), 64<<10)}, close: in.Close}, nil
}

func (p *paprikaFile) Close() error { return p.close() }

// withoutPhotos returns the JSON with a number instead of each picture: "1" for the
// first one in the file. One that is empty stays empty.
func (p *paprikaFile) withoutPhotos() ([]byte, error) {
	for n := 1; ; n++ {
		found, err := p.next()
		if err != nil || !found {
			return p.text, err
		}
		size, err := p.skip()
		if err != nil {
			return p.text, err
		}
		if size == 0 {
			p.text = append(p.text, `""`...)
		} else {
			p.text = strconv.AppendQuote(p.text, strconv.Itoa(n))
		}
	}
}

// openPhoto unpacks a recipe once more, up to picture n.
func openPhoto(f entry, n int) (io.ReadCloser, error) {
	packed, unpacked := maxPaprikaFiles, maxPaprikaFiles
	p, err := openPaprika(f, &packed, &unpacked)
	if err != nil {
		return nil, err
	}
	if err := p.goTo(n); err != nil {
		_ = p.Close()
		return nil, err
	}
	return struct {
		io.Reader
		io.Closer
	}{base64.NewDecoder(base64.RawStdEncoding, &photoText{file: &p.jsonTexts}), p}, nil
}

// goTo reads up to the text of picture n.
func (p *paprikaFile) goTo(n int) error {
	for i := range n {
		if i > 0 {
			if _, err := p.skip(); err != nil {
				return err
			}
		}
		if found, err := p.next(); err != nil {
			return err
		} else if !found {
			return errDamagedPhoto
		}
	}
	return nil
}

// next copies the JSON up to the text of the next picture, which begins then. It is
// false at the end. Whether the JSON is right is left to decode.
func (p *paprikaFile) next() (found bool, err error) {
	for {
		c, err := p.in.ReadByte()
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		switch c {
		case '"':
			if p.atPhoto() {
				return true, nil
			}
			if err := p.copyText(); err != nil {
				return false, err
			}
			continue
		case '{', '[':
			p.depth++
			if p.depth < len(p.levels) {
				p.levels[p.depth].isObject, p.levels[p.depth].key = c == '{', ""
			}
			p.keyNext = c == '{'
		case '}', ']':
			p.depth = max(0, p.depth-1)
			p.keyNext = false
		case ',':
			p.keyNext = p.depth < len(p.levels) && p.levels[p.depth].isObject
		case ':':
			p.keyNext = false
		}
		if p.text = append(p.text, c); len(p.text) > maxPaprikaRecipe {
			return false, errTooLarge
		}
	}
}

// atPhoto reports whether the text that begins is photo_data of the recipe, or data
// of one of its photos.
func (p *paprikaFile) atPhoto() bool {
	l := &p.levels
	switch {
	case p.keyNext || !l[1].isObject:
		return false
	case p.depth == 1:
		return l[1].key == "photo_data"
	}
	return p.depth == 3 && l[1].key == "photos" && !l[2].isObject && l[3].isObject && l[3].key == "data"
}

func (p *paprikaFile) copyText() error {
	start := len(p.text)
	p.text = append(p.text, '"')
	for end := false; !end; {
		part, last, err := p.part()
		if err != nil {
			return err
		}
		if p.text = append(p.text, part...); len(p.text) > maxPaprikaRecipe {
			return errTooLarge
		}
		end = last
	}
	p.text = append(p.text, '"')
	if p.keyNext && p.depth < len(p.levels) {
		// An escaped name of a picture isn't recognised: it only counts as text.
		p.levels[p.depth].key = string(p.text[start+1 : min(len(p.text)-1, start+20)])
	}
	return nil
}

// jsonTexts reads the texts in a JSON that can be too large for the memory. Each one
// has begun already.
type jsonTexts struct {
	in      *bufio.Reader
	escaped bool // the next byte of the text belongs to a backslash
}

// skip reads to the end of a text and says how long it was.
func (j *jsonTexts) skip() (size int, err error) {
	for {
		part, last, err := j.part()
		size += len(part)
		if last || err != nil {
			return size, err
		}
	}
}

// part returns the next part of a text as it is in the JSON, valid until more is
// read. last is set if the text ends there.
func (j *jsonTexts) part() (part []byte, last bool, err error) {
	part, err = j.in.ReadSlice('"')
	if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return nil, false, err
	}
	at := 0 // what is before is plain or belongs to a backslash
	for at < len(part) {
		if j.escaped {
			j.escaped = false
			at++
			continue
		}
		next := bytes.IndexByte(part[at:], '\\')
		if next < 0 {
			break
		}
		at += next + 1
		j.escaped = true
	}
	if at < len(part) && part[len(part)-1] == '"' {
		return part[:len(part)-1], true, nil
	}
	return part, false, nil
}

// photoText is the base64 of a picture without line breaks, the signs at its end and
// the backslashes that a Mac writes before each slash.
type photoText struct {
	file   *jsonTexts
	part   []byte
	last   bool
	escape []byte // what belongs to a backslash so far
	padded bool
}

func (t *photoText) Read(out []byte) (n int, err error) {
	for n < len(out) {
		if len(t.part) == 0 {
			if t.last {
				return n, io.EOF
			}
			if t.part, t.last, err = t.file.part(); err != nil {
				return n, err
			}
			continue
		}
		c := t.part[0]
		t.part = t.part[1:]
		if c == '\\' || len(t.escape) > 0 {
			t.escape = append(t.escape, c)
			if len(t.escape) < 2 || t.escape[1] == 'u' && len(t.escape) < 6 {
				continue
			}
			var text string
			if json.Unmarshal([]byte(`"`+string(t.escape)+`"`), &text) != nil || len(text) != 1 {
				return n, errDamagedPhoto
			}
			c, t.escape = text[0], t.escape[:0]
		}
		switch {
		case strings.IndexByte(" \t\r\n", c) >= 0:
		case c == '=':
			t.padded = true
		case t.padded:
			return n, errDamagedPhoto
		default:
			out[n] = c
			n++
		}
	}
	return n, nil
}
