package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"time"

	"github.com/TZdybel/dogear/internal/store/db"
)

// Status is where an import stands.
type Status string

// An import moves from Queued through Working to one of the others.
const (
	Received   Status = "received"    // saved, waits for someone to start it
	Queued     Status = "queued"      // waits for the worker
	Working    Status = "working"     // being read right now
	Ready      Status = "ready"       // the draft waits for a person
	NeedsVideo Status = "needs_video" // the text of the post is not a whole recipe
	NoRecipe   Status = "no_recipe"
	Failed     Status = "failed"
	Duplicate  Status = "duplicate" // the same post is already here
	Saved      Status = "saved"     // a recipe was made from it
)

// Stage is how far the reading of an import is. It tells the worker where to
// go on after a pause or a restart.
type Stage string

// An import without a stage has not been read yet.
const (
	StageRead    Stage = "read"    // SourceText is there
	StageWatch   Stage = "watch"   // the AI has read the text; Draft is what it found. The video is next
	StageWatched Stage = "watched" // the video was seen as well
)

// Import is one link, text, video or set of photos on its way to becoming a recipe.
type Import struct {
	ID        int64
	SourceURL string // as it was shared, or "" for pasted text without a link
	PageURL   string // the address after short links, or "" until it is known
	Pasted    bool   // SourceText was typed by a person: nothing is downloaded
	Status    Status
	Reason    string // what went wrong, or what it waits for
	Stage     Stage
	Video     string   // file name in the videos folder, or "" if there is none
	Uploaded  bool     // the video was uploaded by a person
	Photos    []string // pictures of the recipe's text, in order; empty once it is a recipe
	Attempts  int      // failed tries since someone last started it
	QueuedAt  time.Time
	NextAt    time.Time // zero: as soon as possible
	BusySince time.Time // since when the AI has had no time for it; zero: it has
	// Revision is another number whenever the draft is another one.
	Revision int64
	// SourceText is what the recipe is read from, and SourceExtra more of
	// it that only the AI needs.
	SourceText  string
	SourceExtra string
	Title       string
	Author      string
	Cover       string
	Draft       *Draft // nil while there is none
	CreatedAt   time.Time
	RemovedAt   time.Time
	RecipeID    int64 // the recipe made from it, if that is not in the trash
	TrashedID   int64 // the recipe made from it, if that is in the trash
}

// URL is the best address known.
func (i *Import) URL() string {
	if i.PageURL != "" {
		return i.PageURL
	}
	return i.SourceURL
}

// CanChange reports whether a page in which no recipe was found may have one the
// next time. Pasted text and a video that was watched stay the same.
func (i *Import) CanChange() bool {
	return i.Status == NoRecipe && i.SourceURL != "" && !i.Pasted && i.Stage != StageWatch && i.Stage != StageWatched
}

// Draft is a recipe that nobody has checked yet. It lives in its import and
// becomes a recipe only when a person saves it.
type Draft struct {
	Recipe Recipe `json:"recipe"`
	// Missing holds codes for what the source does not tell: "ingredients",
	// "amounts", "steps", "temperature" and "time".
	Missing []string `json:"missing,omitempty"`
	// Where says for such a code what it is about: "redukowanie sosu".
	Where map[string][]string `json:"where,omitempty"`
}

// Number gives the ingredients and steps their numbers, with which the form
// recognises lines that were not touched.
func (d *Draft) Number() {
	n := int64(0)
	for i := range d.Recipe.Sections {
		for j := range d.Recipe.Sections[i].Ingredients {
			n++
			d.Recipe.Sections[i].Ingredients[j].ID = n
		}
	}
	for i := range d.Recipe.Steps {
		n++
		d.Recipe.Steps[i].ID = n
	}
}

// MaxPhotos is how many photos one recipe can have. They go to the AI in one
// request, which may not be larger than 20 MB.
const MaxPhotos = 5

// NewImport is what someone shares or pastes.
type NewImport struct {
	SourceURL string   // as it was shared, or ""
	PageURL   string   // the same without tracking, or ""
	Text      string   // the recipe's text, if it was pasted
	Video     string   // file name of an uploaded video; then there is no link
	Photos    []string // pictures of the recipe's text, up to MaxPhotos; then there is no link
	Wait      bool     // only save it, don't put it in the queue
}

// AddImport saves a link or text and puts it in the queue. A link that was
// saved before is not added again: existed is true then, and an import that
// had not been started, had failed or was removed starts now. Nothing starts
// if the link has a recipe, also one in the trash: restored, it would be in
// the cookbook twice.
func (s *Store) AddImport(ctx context.Context, n NewImport, now time.Time) (id int64, existed bool, err error) {
	ms := now.UTC().UnixMilli()
	n.PageURL = cmp.Or(n.PageURL, n.SourceURL)
	err = s.inTx(ctx, func(q *db.Queries) error {
		if n.SourceURL != "" {
			old, err := q.FindImportByURL(ctx, db.FindImportByURLParams{SourceUrl: nullText(n.SourceURL), PageUrl: nullText(n.PageURL)})
			if err == nil {
				id, existed = old.ID, true
				if old.RecipeID.Valid {
					if old.RemovedAt.Valid {
						_, err = q.RestoreImport(ctx, old.ID)
					}
					return err
				}
				if n.Wait && recipeGone(old) {
					_, err := q.ReopenImport(ctx, old.ID)
					return err
				}
				if n.Wait && !old.RemovedAt.Valid {
					return nil
				}
				if n.Wait {
					_, err := q.RestoreImport(ctx, old.ID)
					return err
				}
				return startAgain(ctx, q, old, n.Text, now)
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		p := db.CreateImportParams{
			SourceUrl: nullText(n.SourceURL), PageUrl: n.PageURL, SourceText: n.Text, Status: string(Queued),
			QueuedAt: sql.NullInt64{Int64: ms, Valid: true}, CreatedAt: ms,
		}
		if n.Text != "" {
			p.Pasted = 1
		}
		if n.Video != "" {
			p.Video, p.Uploaded, p.Stage = n.Video, 1, string(StageWatch)
		}
		if p.Photos, err = photosJSON(n.Photos); err != nil {
			return err
		}
		if n.Wait {
			p.Status, p.QueuedAt = string(Received), sql.NullInt64{}
		}
		if id, err = q.CreateImport(ctx, p); err != nil {
			return err
		}
		if n.SourceURL == "" {
			return nil
		}
		// A recipe written by hand may already have this source. Its import
		// may also have been removed.
		recipe, err := q.FindRecipeByURL(ctx, db.FindRecipeByURLParams{SourceUrl: n.SourceURL, PageUrl: n.PageURL})
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		existed = true
		_, err = q.CloseImport(ctx, db.CloseImportParams{RecipeID: sql.NullInt64{Int64: recipe, Valid: true}, ID: id})
		return err
	})
	if err != nil {
		return 0, false, fmt.Errorf("saving link: %w", err)
	}
	return id, existed, nil
}

// startAgain starts a known import without a recipe again if that makes sense
// after it was shared once more.
func startAgain(ctx context.Context, q *db.Queries, old db.Import, text string, now time.Time) error {
	if text != "" && Status(old.Status) != Working {
		_, err := q.StartImportFromText(ctx, db.StartImportFromTextParams{Now: nullTime(now), SourceText: text, ID: old.ID})
		return err
	}
	known := importFrom(old)
	status := known.Status
	if known.CanChange() {
		status = Failed // for the person who shares it, it is the same
	}
	switch status {
	case Received, Failed, Saved, Duplicate: // what a duplicate repeats may be gone by now
		_, err := q.StartImport(ctx, db.StartImportParams{Now: nullTime(now), ID: old.ID})
		return err
	case NeedsVideo, NoRecipe: // sharing it once more is like a tap
		if Stage(old.Stage) == StageWatch && !old.RemovedAt.Valid {
			_, err := q.StartVideo(ctx, db.StartVideoParams{Now: nullTime(now), ID: old.ID})
			return err
		}
	}
	if old.RemovedAt.Valid {
		_, err := q.RestoreImport(ctx, old.ID)
		return err
	}
	return nil
}

// recipeLives reports whether a recipe is there and not in the trash.
func (s *Store) recipeLives(ctx context.Context, q *db.Queries, id sql.NullInt64) bool {
	if !id.Valid {
		return false
	}
	r, err := q.GetRecipe(ctx, id.Int64)
	return err == nil && !r.DeletedAt.Valid
}

// recipeGone reports whether an import became a recipe that was deleted for
// good. Its link counts as new when it is shared again.
func recipeGone(i db.Import) bool { return Status(i.Status) == Saved && !i.RecipeID.Valid }

// ListReview returns up to limit imports for the "To review" page, newest
// first. Those with a recipe are not among them, except for shared, the one
// that someone has just shared.
func (s *Store) ListReview(ctx context.Context, shared int64, limit int) ([]Import, error) {
	rows, err := s.queries.ListReview(ctx, db.ListReviewParams{Shared: shared, Max: int64(limit)})
	if err != nil {
		return nil, fmt.Errorf("listing links to review: %w", err)
	}
	out := make([]Import, 0, len(rows))
	for _, r := range rows {
		i := importFrom(r.Import)
		if r.LiveRecipe == 0 {
			i.RecipeID, i.TrashedID = 0, i.RecipeID
		}
		out = append(out, i)
	}
	return out, nil
}

// ListImports returns up to limit imports that are not removed, newest
// first, also those whose recipe was deleted.
func (s *Store) ListImports(ctx context.Context, limit int) ([]Import, error) {
	rows, err := s.queries.ListImports(ctx, int64(limit))
	if err != nil {
		return nil, fmt.Errorf("listing links: %w", err)
	}
	out := make([]Import, 0, len(rows))
	for _, r := range rows {
		i := importFrom(r.Import)
		if r.LiveRecipe == 0 {
			i.RecipeID, i.TrashedID = 0, i.RecipeID
		}
		out = append(out, i)
	}
	return out, nil
}

// GetImport returns one import, also a removed one.
func (s *Store) GetImport(ctx context.Context, id int64) (*Import, error) {
	var out Import
	err := s.inTx(ctx, func(q *db.Queries) error {
		row, err := q.GetImport(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		out = importFrom(row)
		if !s.recipeLives(ctx, q, row.RecipeID) {
			out.RecipeID, out.TrashedID = 0, out.RecipeID
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading import %d: %w", id, err)
	}
	return &out, nil
}

// CountOpenImports returns how many imports did not become a recipe yet.
func (s *Store) CountOpenImports(ctx context.Context) (int, error) {
	n, err := s.queries.CountOpenImports(ctx)
	if err != nil {
		return 0, fmt.Errorf("counting links: %w", err)
	}
	return int(n), nil
}

// StartImport puts an import in the queue, from the beginning.
func (s *Store) StartImport(ctx context.Context, id int64, now time.Time) error {
	return one(s.queries.StartImport(ctx, db.StartImportParams{Now: nullTime(now), ID: id}))
}

// StartImportFromText does the same, but reads the recipe from text that a
// person pasted. The link is kept.
func (s *Store) StartImportFromText(ctx context.Context, id int64, text string, now time.Time) error {
	return one(s.queries.StartImportFromText(ctx, db.StartImportFromTextParams{Now: nullTime(now), SourceText: text, ID: id}))
}

// StartVideo lets the worker watch the video of a post whose text was read
// before. It returns ErrNotFound if there is nothing to watch.
func (s *Store) StartVideo(ctx context.Context, id int64, now time.Time) error {
	return one(s.queries.StartVideo(ctx, db.StartVideoParams{Now: nullTime(now), ID: id}))
}

// StartWaitingVideos does the same for all posts that wait for it.
func (s *Store) StartWaitingVideos(ctx context.Context, now time.Time) (int64, error) {
	return s.queries.StartWaitingVideos(ctx, nullTime(now))
}

// StartUpload puts an import in the queue with a video that a person
// uploaded. The link is kept.
func (s *Store) StartUpload(ctx context.Context, id int64, video string, now time.Time) error {
	return one(s.queries.StartUpload(ctx, db.StartUploadParams{Now: nullTime(now), Video: video, ID: id}))
}

// RemoveImport takes an import off the list. It can be restored for
// TrashDays.
func (s *Store) RemoveImport(ctx context.Context, id int64, now time.Time) error {
	return one(s.queries.RemoveImport(ctx, db.RemoveImportParams{RemovedAt: nullTime(now), ID: id}))
}

// RestoreImport puts a removed import back on the list.
func (s *Store) RestoreImport(ctx context.Context, id int64) error {
	return one(s.queries.RestoreImport(ctx, id))
}

// PurgeImports deletes for good what was removed before the given time.
func (s *Store) PurgeImports(ctx context.Context, before time.Time) (int64, error) {
	n, err := s.queries.PurgeImports(ctx, nullTime(before))
	if err != nil {
		return 0, fmt.Errorf("deleting removed links: %w", err)
	}
	return n, nil
}

// SaveDraft makes a recipe from a checked draft and closes its import. Unlike
// CreateRecipe it keeps r.Rating: a draft is often checked after cooking. It
// returns ErrChanged if someone else has already done so, and ErrKnown if the
// link has another recipe, also one in the trash.
func (s *Store) SaveDraft(ctx context.Context, importID int64, r *Recipe, now time.Time) (int64, error) {
	var id int64
	err := s.inTx(ctx, func(q *db.Queries) error {
		old, err := q.GetImport(ctx, importID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if s.recipeLives(ctx, q, old.RecipeID) {
			return ErrChanged
		}
		_, err = q.FindRecipeByURL(ctx, db.FindRecipeByURLParams{SourceUrl: old.SourceUrl.String, PageUrl: old.PageUrl})
		if err == nil || old.RecipeID.Valid {
			return ErrKnown
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if id, err = createRecipe(ctx, q, r, now); err != nil {
			return err
		}
		if r.Rating != nil {
			if _, err := q.SetRating(ctx, db.SetRatingParams{Rating: nullInt(r.Rating), ID: id}); err != nil {
				return err
			}
		}
		n, err := q.CloseImport(ctx, db.CloseImportParams{RecipeID: sql.NullInt64{Int64: id, Valid: true}, ID: importID})
		if err == nil && n == 0 {
			return ErrChanged
		}
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("saving draft %d: %w", importID, err)
	}
	return id, nil
}

// ---- For the worker ----

// ClaimImport takes the next import that is due, or returns nil.
func (s *Store) ClaimImport(ctx context.Context, now time.Time) (*Import, error) {
	row, err := s.queries.ClaimImport(ctx, nullTime(now))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("taking an import from the queue: %w", err)
	}
	i := importFrom(row)
	return &i, nil
}

// NextImportAt returns when the next waiting import is due. It is zero if
// none waits for a certain time.
func (s *Store) NextImportAt(ctx context.Context) (time.Time, error) {
	ms, err := s.queries.NextImportAt(ctx)
	if err != nil || ms == 0 {
		return time.Time{}, err
	}
	return time.UnixMilli(ms).UTC(), nil
}

// RequeueImport puts a running import back in the queue until next. A zero
// time means at once. busySince goes into Import.BusySince.
func (s *Store) RequeueImport(ctx context.Context, id int64, reason string, attempts int, next, busySince time.Time) error {
	p := db.RequeueImportParams{Reason: reason, Attempts: int64(attempts), ID: id}
	if !busySince.IsZero() {
		p.BusySince = nullTime(busySince)
	}
	if !next.IsZero() {
		p.NextAt = nullTime(next)
	}
	return one(s.queries.RequeueImport(ctx, p))
}

// RecoverImports puts imports back in the queue that were running when the
// app was cut off. After the third time they count as failed, so that an
// import that crashes the app can't do so for ever.
func (s *Store) RecoverImports(ctx context.Context) (int64, error) {
	return s.queries.RecoverImports(ctx)
}

// SaveImportSource keeps what was downloaded, so that waiting for the AI
// doesn't mean downloading it again.
func (s *Store) SaveImportSource(ctx context.Context, i *Import) error {
	return one(s.queries.SaveImportSource(ctx, db.SaveImportSourceParams{
		PageUrl: i.PageURL, SourceText: i.SourceText, SourceExtra: i.SourceExtra,
		Title: i.Title, Author: i.Author, Cover: i.Cover, ID: i.ID,
	}))
}

// SaveImportText keeps what the AI read from the photos of an import, and what
// that used up, so that they are not read twice.
func (s *Store) SaveImportText(ctx context.Context, id int64, text string, r Result) error {
	return one(s.queries.SaveImportText(ctx, db.SaveImportTextParams{
		SourceText: text, AiModel: r.Model, TokensIn: int64(r.TokensIn), TokensOut: int64(r.TokensOut), ID: id,
	}))
}

// SaveTextDraft keeps what the AI found in the text of a post before its
// video is watched.
func (s *Store) SaveTextDraft(ctx context.Context, id int64, r Result) error {
	draft, err := draftJSON(r.Draft)
	if err != nil {
		return err
	}
	return one(s.queries.SaveTextDraft(ctx, db.SaveTextDraftParams{
		Draft: draft, AiModel: r.Model, TokensIn: int64(r.TokensIn), TokensOut: int64(r.TokensOut), ID: id,
	}))
}

// SaveImportVideo remembers which file belongs to a running import.
func (s *Store) SaveImportVideo(ctx context.Context, id int64, video string) error {
	return one(s.queries.SaveImportVideo(ctx, db.SaveImportVideoParams{Video: video, ID: id}))
}

// Videos returns the names of all videos that are still needed.
func (s *Store) Videos(ctx context.Context) ([]string, error) {
	names, err := s.queries.ListVideos(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing videos: %w", err)
	}
	return names, nil
}

// Result is how an import ended.
type Result struct {
	Status              Status
	Reason              string
	Stage               Stage
	Draft               *Draft
	Model               string
	TokensIn, TokensOut int
}

// FinishImport stores the result of a running import.
func (s *Store) FinishImport(ctx context.Context, id int64, r Result) error {
	draft, err := draftJSON(r.Draft)
	if err != nil {
		return err
	}
	return one(s.queries.FinishImport(ctx, db.FinishImportParams{
		Status: string(r.Status), Reason: r.Reason, Stage: string(r.Stage), Draft: draft, AiModel: r.Model,
		TokensIn: int64(r.TokensIn), TokensOut: int64(r.TokensOut), ID: id,
	}))
}

func photosJSON(names []string) (string, error) {
	if len(names) == 0 {
		return "", nil
	}
	data, err := json.Marshal(names)
	return string(data), err
}

func photosFrom(list string) (names []string, err error) {
	if list == "" {
		return nil, nil
	}
	if err := json.Unmarshal([]byte(list), &names); err != nil {
		return nil, fmt.Errorf("reading a list of photos: %w", err)
	}
	return names, nil
}

func draftJSON(d *Draft) (string, error) {
	if d == nil {
		return "", nil
	}
	d.Number()
	data, err := json.Marshal(d)
	return string(data), err
}

// FindOther looks for the same post under another import or recipe, also one
// in the trash. Both numbers are 0 if there is none.
func (s *Store) FindOther(ctx context.Context, id int64, pageURL string) (importID, recipeID int64, err error) {
	err = s.inTx(ctx, func(q *db.Queries) error {
		other, err := q.FindImportByURL(ctx, db.FindImportByURLParams{SourceUrl: nullText(pageURL), PageUrl: nullText(pageURL)})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil && other.ID != id && (other.RecipeID.Valid || !other.RemovedAt.Valid && !recipeGone(other)) {
			importID, recipeID = other.ID, other.RecipeID.Int64
			return nil
		}
		recipeID, err = q.FindRecipeByURL(ctx, db.FindRecipeByURLParams{SourceUrl: pageURL, PageUrl: pageURL})
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	})
	return importID, recipeID, err
}

// MarkDuplicate ends an import because the same post is already here.
// recipe is the recipe made from it, or 0.
func (s *Store) MarkDuplicate(ctx context.Context, id, recipe int64) error {
	return one(s.queries.MarkDuplicate(ctx, db.MarkDuplicateParams{RecipeID: sql.NullInt64{Int64: recipe, Valid: recipe != 0}, ID: id}))
}

func importFrom(r db.Import) Import {
	i := Import{
		ID: r.ID, SourceURL: r.SourceUrl.String, PageURL: r.PageUrl, Pasted: r.Pasted == 1, Status: Status(r.Status), Reason: r.Reason,
		Stage: Stage(r.Stage), Video: r.Video, Uploaded: r.Uploaded == 1,
		Attempts: int(r.Attempts), QueuedAt: timeFrom(r.QueuedAt), NextAt: timeFrom(r.NextAt), BusySince: timeFrom(r.BusySince), SourceText: r.SourceText,
		SourceExtra: r.SourceExtra, Title: r.Title, Author: r.Author, Cover: r.Cover,
		CreatedAt: time.UnixMilli(r.CreatedAt).UTC(), RemovedAt: timeFrom(r.RemovedAt), RecipeID: r.RecipeID.Int64,
	}
	i.Revision = r.QueuedAt.Int64 ^ int64(crc32.ChecksumIEEE([]byte(r.Draft)))
	i.Photos, _ = photosFrom(r.Photos)
	if r.Draft != "" {
		var d Draft
		if json.Unmarshal([]byte(r.Draft), &d) == nil {
			i.Draft = &d
		}
	}
	return i
}

func timeFrom(n sql.NullInt64) time.Time {
	if !n.Valid {
		return time.Time{}
	}
	return time.UnixMilli(n.Int64).UTC()
}

func nullTime(t time.Time) sql.NullInt64 {
	return sql.NullInt64{Int64: t.UTC().UnixMilli(), Valid: true}
}

func nullText(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }
