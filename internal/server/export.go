package server

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/picture"
	"github.com/TZdybel/dogear/internal/store"
)

// exportVersion changes when the meaning of a field in the export does.
const exportVersion = 1

// The export is meant for other programs too, so it has its own types: the
// database can change without changing the file. Nothing in it is a setting
// or a key.
type (
	exportRecipe struct {
		ID          int64           `json:"id"`
		Title       string          `json:"title"`
		Language    string          `json:"language"`
		Categories  []string        `json:"categories"`
		Servings    *int            `json:"servings"`
		PrepMinutes *int            `json:"prep_minutes"`
		CookMinutes *int            `json:"cook_minutes"`
		Rating      *int            `json:"rating"` // 0 to 10; null: not rated
		Notes       string          `json:"notes"`
		Sections    []exportSection `json:"sections"`
		Steps       []exportStep    `json:"steps"`
		Picture     string          `json:"picture"` // the file in this ZIP, or ""
		// PicturePlace is the middle of the part that the cookbook shows, in
		// percent of the width and height.
		PicturePlace *[2]float64 `json:"picture_place,omitempty"`
		// PictureSquare is the side of that part, in percent of the shorter
		// side. It is missing if the whole picture is shown.
		PictureSquare float64    `json:"picture_square,omitempty"`
		Author        string     `json:"author"`
		SourceURL     string     `json:"source_url"`
		Original      string     `json:"original_text"`
		Calories      string     `json:"author_calories"`
		CreatedAt     *time.Time `json:"created_at,omitempty"`
		DeletedAt     *time.Time `json:"deleted_at,omitempty"` // in the trash since
	}
	exportSection struct {
		Name        string             `json:"name"`
		Ingredients []exportIngredient `json:"ingredients"`
	}
	exportIngredient struct {
		Text            string   `json:"text"` // the whole line, as Dogear shows it
		Amount          *float64 `json:"amount"`
		AmountMax       *float64 `json:"amount_max,omitempty"`
		Unit            string   `json:"unit"`
		Name            string   `json:"name"`
		NameAfterAmount string   `json:"name_after_amount"`
		Remark          string   `json:"remark"`
		Original        string   `json:"original_text"`
		// Source is "" (typed), "stated", "video", "guessed" or "confirmed".
		Source string `json:"amount_source"`
		Quote  string `json:"video_quote,omitempty"`
	}
	exportStep struct {
		Text      string `json:"text"`
		Guessed   bool   `json:"guessed,omitempty"`
		FromVideo bool   `json:"from_video,omitempty"`
	}
	exportImport struct {
		ID        int64     `json:"id"`
		SourceURL string    `json:"source_url"`
		Status    string    `json:"status"`
		Reason    string    `json:"reason,omitempty"`
		Title     string    `json:"title"`
		Text      string    `json:"original_text"`
		CreatedAt time.Time `json:"created_at"`
		// What Dogear needs to go on with it.
		PageURL  string              `json:"page_url,omitempty"`
		Stage    string              `json:"stage,omitempty"`
		Pasted   bool                `json:"pasted,omitempty"`
		Uploaded bool                `json:"uploaded,omitempty"`
		Photos   []string            `json:"photos,omitempty"` // of the recipe's text: files in this ZIP
		Missing  []string            `json:"missing,omitempty"`
		About    map[string][]string `json:"missing_about,omitempty"`
		Draft    *exportRecipe       `json:"draft,omitempty"`
	}
)

// handleExport sends everything in one ZIP. It is put together while it is
// being sent, one recipe and one picture at a time.
func (s *server) handleExport(w http.ResponseWriter, r *http.Request) {
	if s.refuseCrossSite(w, r) {
		return
	}
	if !s.exporting.TryLock() {
		http.Error(w, s.tr().T("error_export_busy"), http.StatusServiceUnavailable)
		return
	}
	defer s.exporting.Unlock()
	ids, err := s.Store.AllRecipes(r.Context())
	if err != nil {
		s.fail(w, "exporting", err)
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(uploadTime))
	now := s.Now().In(s.zone())
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="dogear-`+now.Format(time.DateOnly)+`.zip"`)
	pictures, err := s.export(r.Context(), w, ids, now)
	if err != nil {
		s.Logger.Error("exporting", "err", err)
		panic(http.ErrAbortHandler) // the browser must not take half a file for a whole one
	}
	s.Logger.Info("exported", "recipes", len(ids), "pictures", pictures)
}

// refuseCrossSite answers requests that come from another website. A browser would not
// show it the file, but it could keep Dogear busy.
func (s *server) refuseCrossSite(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") != "cross-site" {
		return false
	}
	http.Error(w, s.tr().T("error_forbidden"), http.StatusForbidden)
	return true
}

func (s *server) export(ctx context.Context, w io.Writer, ids []int64, now time.Time) (pictures int, err error) {
	z := zip.NewWriter(w)
	out, err := z.CreateHeader(&zip.FileHeader{Name: "dogear.json", Method: zip.Deflate, Modified: now})
	if err != nil {
		return 0, err
	}
	covers := map[string]string{} // the file in the ZIP → the picture's name
	list := func(name string, n int, item func(int) (any, error)) error {
		if _, err := fmt.Fprintf(out, ",\n%q: [", name); err != nil {
			return err
		}
		first := true
		for i := range n {
			v, err := item(i)
			if err != nil {
				return err
			}
			if v == nil {
				continue
			}
			data, err := json.MarshalIndent(v, "", "  ")
			if err != nil {
				return err
			}
			sep := ",\n"
			if first {
				sep, first = "\n", false
			}
			if _, err := out.Write(append([]byte(sep), data...)); err != nil {
				return err
			}
		}
		_, err := io.WriteString(out, "\n]")
		return err
	}

	head, err := json.Marshal(map[string]string{"app": "Dogear " + s.Version, "exported_at": now.Format(time.RFC3339)})
	if err != nil {
		return 0, err
	}
	if _, err := fmt.Fprintf(out, "{\n\"format_version\": %d,\n\"made_by\": %s", exportVersion, head); err != nil {
		return 0, err
	}
	if err := list("recipes", len(ids), func(i int) (any, error) {
		recipe, err := s.Store.GetAnyRecipe(ctx, ids[i])
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil // deleted for good a moment ago
		}
		if err != nil {
			return nil, err
		}
		e := s.exportRecipe(recipe, covers)
		e.ID, e.CreatedAt = recipe.ID, &recipe.CreatedAt
		if !recipe.DeletedAt.IsZero() {
			e.DeletedAt = &recipe.DeletedAt
		}
		return e, nil
	}); err != nil {
		return 0, err
	}
	imports, err := s.Store.ListImports(ctx, exportLimit)
	if err != nil {
		return 0, err
	}
	if err := list("to_review", len(imports), func(n int) (any, error) {
		i := &imports[n]
		if i.RecipeID != 0 {
			return nil, nil // it is in the cookbook
		}
		e := exportImport{ID: i.ID, SourceURL: i.SourceURL, Status: string(i.Status), Reason: i.Reason, Title: i.Title, Text: i.SourceText, CreatedAt: i.CreatedAt,
			PageURL: i.PageURL, Stage: string(i.Stage), Pasted: i.Pasted, Uploaded: i.Uploaded}
		for _, name := range i.Photos {
			file := "pictures/" + picture.Large(name)
			e.Photos, covers[file] = append(e.Photos, file), name
		}
		if i.Draft != nil {
			e.Draft, e.Missing, e.About = s.exportRecipe(draftRecipe(i), covers), i.Draft.Missing, i.Draft.Where
		}
		return e, nil
	}); err != nil {
		return 0, err
	}
	if _, err := io.WriteString(out, "\n}\n"); err != nil {
		return 0, err
	}

	for file, name := range covers {
		if err := s.exportPicture(z, file, name, now); err != nil {
			return 0, err
		}
	}
	return len(covers), z.Close()
}

// exportLimit is more links than anyone has.
const exportLimit = 1_000_000

func (s *server) exportPicture(z *zip.Writer, file, name string, now time.Time) error {
	in, err := s.Pictures.Read(name)
	if errors.Is(err, fs.ErrNotExist) {
		s.Logger.Warn("a picture was deleted during the export", "picture", name)
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	// A JPEG doesn't get smaller.
	out, err := z.CreateHeader(&zip.FileHeader{Name: file, Method: zip.Store, Modified: now})
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return err
}

func (s *server) exportRecipe(r *store.Recipe, covers map[string]string) *exportRecipe {
	e := &exportRecipe{
		Title: r.Title, Language: r.Language, Categories: r.Categories, Servings: r.Servings, PrepMinutes: r.PrepMinutes, CookMinutes: r.CookMinutes,
		Rating: r.Rating, Notes: r.Notes, Author: r.Author, SourceURL: r.SourceURL, Original: r.Original, Calories: r.Calories,
		Sections: []exportSection{}, Steps: []exportStep{},
	}
	if e.Categories == nil {
		e.Categories = []string{}
	}
	if r.Cover != "" {
		if in, err := s.Pictures.Read(r.Cover); err != nil {
			s.Logger.Warn("a picture is missing in the export", "recipe", r.ID, "err", err)
		} else {
			_ = in.Close()
			x, y := picture.Middle(r.Cover)
			e.Picture, e.PicturePlace = "pictures/"+picture.Large(r.Cover), &[2]float64{x, y}
			e.PictureSquare = picture.Square(r.Cover)
			covers[e.Picture] = r.Cover
		}
	}
	for _, sec := range r.Sections {
		out := exportSection{Name: sec.Name, Ingredients: []exportIngredient{}}
		for _, i := range sec.Ingredients {
			out.Ingredients = append(out.Ingredients, s.exportIngredient(r.Language, i.Parts, i.Source, i.Quote))
		}
		e.Sections = append(e.Sections, out)
	}
	for _, st := range r.Steps {
		e.Steps = append(e.Steps, exportStep{Text: st.Text, Guessed: st.Guessed, FromVideo: st.FromVideo})
	}
	return e
}

func (s *server) exportIngredient(lang string, p ingredient.Parts, source store.AmountSource, quote string) exportIngredient {
	return exportIngredient{
		Text: strings.ReplaceAll(s.lines(lang).String(p), "\u00a0", " "), Amount: p.Amount, AmountMax: p.AmountMax, Unit: p.Unit,
		Name: p.Name, NameAfterAmount: p.NameAfterAmount, Remark: p.Remark, Original: p.Original, Source: string(source), Quote: quote,
	}
}
