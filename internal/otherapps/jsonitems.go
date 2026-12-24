package otherapps

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	byteOrderMark = "\ufeff"
	// dataPicture is how a picture in a text begins.
	dataPicture = "data:image/"
)

var errBrokenJSON = fmt.Errorf("%w: the JSON is broken or ends too early", ErrUnknown)

// jsonItems goes through a JSON of any size once, and has only one recipe of it in
// memory. Pictures in it never get there.
type jsonItems struct {
	jsonTexts
	at       int64 // how much was read
	left     int64 // how much text may still come
	item     []byte
	tooLarge bool // the item has more than fits
}

func newJSONItems(file io.ReaderAt, size int64) *jsonItems {
	return &jsonItems{jsonTexts: jsonTexts{in: bufio.NewReaderSize(io.NewSectionReader(file, 0, size), 64<<10)}, left: maxSchemaText}
}

// isJSON reports whether a file begins like a JSON that can hold recipes.
func isJSON(file io.ReaderAt, size int64) bool {
	c, err := newJSONItems(file, size).first()
	return err == nil && (c == '{' || c == '[')
}

// each calls do for each item in the lists "recipes" and "@graph", or in the one that
// the JSON is. Without a list, the JSON itself is the only item. An item that is too
// large is nil. It is valid until do returns.
func (j *jsonItems) each(do func(item []byte, list string) error) error {
	c, err := j.first()
	if err != nil {
		return err
	}
	switch c {
	case '[':
		err = j.list("", do)
	case '{':
		err = j.object(do)
	default:
		err = errBrokenJSON
	}
	if err != nil {
		return err
	}
	if _, err = j.token(); errors.Is(err, io.EOF) {
		return nil
	} else if err != nil {
		return err
	}
	return errBrokenJSON
}

func (j *jsonItems) first() (byte, error) {
	if mark, _ := j.in.Peek(len(byteOrderMark)); string(mark) == byteOrderMark {
		n, _ := j.in.Discard(len(mark))
		j.at += int64(n)
	}
	return j.token()
}

// list reads what is behind the bracket of a list.
func (j *jsonItems) list(name string, do func(item []byte, list string) error) error {
	c, err := j.token()
	if err != nil {
		return ended(err)
	}
	for c != ']' {
		if err := j.value(c); err != nil {
			return err
		}
		if j.tooLarge {
			j.item = nil
		}
		if err := do(j.item, name); err != nil {
			return err
		}
		if c, err = j.next(']'); err != nil {
			return err
		}
	}
	return nil
}

// object reads what is behind the bracket of an object. Its lists of recipes count
// more than the object itself.
func (j *jsonItems) object(do func(item []byte, list string) error) error {
	c, err := j.token()
	if err != nil {
		return ended(err)
	}
	own, tooLarge, hasList := []byte("{"), false, false
	for c != '}' {
		if c != '"' {
			return errBrokenJSON
		}
		if err := j.value(c); err != nil {
			return err
		}
		key := string(j.item)
		if c, err = j.token(); err != nil {
			return ended(err)
		} else if c != ':' {
			return errBrokenJSON
		}
		if c, err = j.token(); err != nil {
			return ended(err)
		}
		if name := strings.Trim(key, `"`); c == '[' && (name == "recipes" || name == "@graph") {
			hasList = true
			err = j.list(name, do)
		} else if err = j.value(c); err == nil {
			if tooLarge = tooLarge || j.tooLarge || len(own)+len(key)+len(j.item) > int(maxSchemaRecipe); !tooLarge {
				if len(own) > 1 {
					own = append(own, ',')
				}
				own = append(append(append(own, key...), ':'), j.item...)
			}
		}
		if err != nil {
			return err
		}
		if c, err = j.next('}'); err != nil {
			return err
		}
	}
	if hasList {
		return nil
	}
	if own = append(own, '}'); tooLarge {
		own = nil
	}
	return do(own, "")
}

// next goes on to the beginning of the next value, or to the end of the list or
// object.
func (j *jsonItems) next(end byte) (byte, error) {
	c, err := j.token()
	if err != nil {
		return 0, ended(err)
	}
	if c == end {
		return c, nil
	}
	if c != ',' {
		return 0, errBrokenJSON
	}
	if c, err = j.token(); err != nil {
		return 0, ended(err)
	}
	if c == end {
		return 0, errBrokenJSON
	}
	return c, nil
}

// token is the next byte that isn't a space.
func (j *jsonItems) token() (byte, error) {
	for {
		c, err := j.byte()
		if err != nil || strings.IndexByte(" \t\r\n", c) < 0 {
			return c, err
		}
	}
}

func (j *jsonItems) byte() (byte, error) {
	c, err := j.in.ReadByte()
	if err != nil {
		return 0, err
	}
	return c, j.count(1)
}

func (j *jsonItems) count(n int) error {
	j.at += int64(n)
	if j.left -= int64(n); j.left < 0 {
		return fmt.Errorf("%w: more than %d bytes of recipes", ErrTooMuch, maxSchemaText)
	}
	return nil
}

func ended(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return errBrokenJSON
	}
	return err
}

// value reads the value that begins with c into item.
func (j *jsonItems) value(c byte) error {
	j.item, j.tooLarge = j.item[:0], false
	for depth := 0; ; {
		var err error
		switch c {
		case '"':
			err = j.text()
		case '{', '[':
			depth++
			j.put(c)
		case '}', ']':
			depth--
			j.put(c)
		default:
			j.put(c)
		}
		if err != nil {
			return ended(err)
		}
		if depth <= 0 {
			if strings.IndexByte(`"}]`, c) >= 0 {
				break
			}
			if end, _ := j.in.Peek(1); len(end) == 0 || bytes.IndexByte([]byte(",]} \t\r\n"), end[0]) >= 0 {
				break
			}
		}
		if c, err = j.byte(); err != nil {
			return ended(err)
		}
	}
	if !j.tooLarge && !json.Valid(j.item) {
		return errBrokenJSON
	}
	return nil
}

func (j *jsonItems) put(part ...byte) {
	if j.tooLarge = j.tooLarge || int64(len(j.item)+len(part)) > maxSchemaRecipe; !j.tooLarge {
		j.item = append(j.item, part...)
	}
}

// text copies a text that has begun. Of a picture it notes only where it stands.
func (j *jsonItems) text() error {
	start, _ := j.in.Peek(len(dataPicture) + 1)
	if bytes.HasPrefix(start, []byte(dataPicture)) || bytes.HasPrefix(start, []byte(`data:image\/`)) {
		j.put(strconv.AppendQuote(nil, dataPicture+strconv.FormatInt(j.at, 10))...)
		n, err := j.skip()
		j.at += int64(n) + 1
		return err
	}
	j.put('"')
	for {
		part, last, err := j.part()
		if err != nil {
			return err
		}
		j.put(part...)
		if last {
			j.put('"')
			return j.count(len(part) + 1)
		}
		if err := j.count(len(part)); err != nil {
			return err
		}
	}
}

// picture finds the first picture that is inside the JSON, and where it stands.
// Links to others are never followed.
func (m *schemaReading) picture() (at int64, ok bool) {
	for _, v := range itemsOf(m.object["image"]) {
		text, _ := part(v, "url").(string)
		if number, found := strings.CutPrefix(text, dataPicture); found {
			if at, err := strconv.ParseInt(number, 10, 64); err == nil {
				return at, true
			}
		}
	}
	return 0, false
}

// openDataPicture decodes the picture at this place of the JSON. What it says about
// its format can be wrong, so only its bytes count.
func openDataPicture(file io.ReaderAt, size, at int64) (io.ReadCloser, error) {
	in := bufio.NewReaderSize(io.NewSectionReader(file, at, max(0, size-at)), 64<<10)
	head, err := in.Peek(100)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	before, _, found := bytes.Cut(head, []byte(","))
	if !found || !bytes.HasSuffix(before, []byte(";base64")) {
		return nil, errDamagedPhoto
	}
	if _, err := in.Discard(len(before) + 1); err != nil {
		return nil, err
	}
	return io.NopCloser(base64.NewDecoder(base64.RawStdEncoding, &photoText{file: &jsonTexts{in: in}})), nil
}
