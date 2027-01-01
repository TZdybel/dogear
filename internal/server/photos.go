package server

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"time"

	"github.com/TZdybel/dogear/internal/picture"
	"github.com/TZdybel/dogear/internal/store"
)

var errManyPhotos = errors.New("more photos than one recipe can have")

// photoView is a photo of a recipe's text.
type photoView struct {
	Name  string
	URL   string // the whole photo
	Small string
}

func photoViews(names []string) []photoView {
	var out []photoView
	for _, name := range names {
		out = append(out, photoView{Name: name, URL: cover(name), Small: smallCover(name)})
	}
	return out
}

// handlePhotosPage offers to read a recipe from photos.
func (s *server) handlePhotosPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, http.StatusOK, "photos", s.photosPage(r, nil))
}

func (s *server) photosPage(r *http.Request, names []string) photosPage {
	return photosPage{page: s.page(r, "add", s.tr().T("photos_title")), ImportsOff: s.Wake == nil, Photos: photoViews(names), Most: store.MaxPhotos}
}

// handlePhotos starts an import. Our script has sent the photos one by one before
// and gives only their names. Without it, the files are in the form.
func (s *server) handlePhotos(w http.ResponseWriter, r *http.Request) {
	form, names, err := s.receivePhotos(w, r, func(url.Values) bool { return s.Wake == nil })
	sent := names
	for _, name := range form["photo"] {
		if name != picture.Place(name, 50, 50, 0) || s.Pictures.Prepare(name) != nil {
			err = errors.Join(err, picture.ErrMissing)
			continue
		}
		sent = append(sent, name)
	}
	if len(sent) > store.MaxPhotos {
		sent, err = sent[:store.MaxPhotos], errors.Join(err, errManyPhotos)
	}
	message, status := "", 0
	switch {
	case s.Wake == nil:
		message, status = "imports_off", http.StatusConflict
	case err != nil:
		message, status = s.photoProblem(err)
	case len(sent) == 0:
		message, status = "error_photos_none", http.StatusUnprocessableEntity
	}
	if message != "" {
		p := s.photosPage(r, sent)
		p.Error = s.tr().T(message, "Limit", store.MaxPhotos)
		s.render(w, status, "photos", p)
		return
	}
	r, done := storing(r)
	defer done()
	if id, _, ok := s.addImport(w, r, "photos", store.NewImport{Photos: sent}); ok {
		toAdded(w, r, id, false)
	}
}

// storing is for what must be stored even if the phone goes away. Receiving photos
// may take longer than saveTime, so the time begins after that.
func storing(r *http.Request) (*http.Request, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), saveTime)
	return r.WithContext(ctx), cancel
}

// receivePhotos reads a form with files while it arrives: the files in the field
// "photos" become pictures one by one, and all others are left out. No file is
// written to the disk as it came. skip is asked before each photo, with the fields
// that came before it, and says whether the photos are of no use.
func (s *server) receivePhotos(w http.ResponseWriter, r *http.Request, skip func(url.Values) bool) (form url.Values, names []string, err error) {
	const limit = store.MaxPhotos*maxUpload + maxShare + formRoom
	form = url.Values{}
	if r.ContentLength > limit {
		return form, nil, &http.MaxBytesError{Limit: limit}
	}
	rc := http.NewResponseController(w)
	end := time.Now().Add(uploadTime)
	_ = rc.SetWriteDeadline(end.Add(time.Minute))
	r.Body = http.MaxBytesReader(w, &patient{body: r.Body, rc: rc, end: end}, limit)
	parts, err := r.MultipartReader()
	if err != nil {
		return form, nil, err
	}
	room := int64(maxShare) // for everything but the photos
	for {
		part, err := parts.NextPart()
		if err == io.EOF { //nolint:errorlint // one that is wrapped means that the end is missing
			return form, names, nil
		}
		if err != nil {
			return form, names, err
		}
		if part.FileName() == "" || part.FormName() != "photos" {
			text, err := io.ReadAll(io.LimitReader(part, room+1))
			if err != nil {
				return form, names, err
			}
			if room -= int64(len(text)); room < 0 {
				return form, names, &http.MaxBytesError{Limit: maxShare}
			}
			if part.FileName() == "" {
				form.Add(part.FormName(), string(text))
			}
			continue
		}
		if skip(form) {
			continue // reading the next part passes over this one
		}
		if len(names) == store.MaxPhotos {
			return form, names, errManyPhotos
		}
		data, err := io.ReadAll(io.LimitReader(part, maxUpload+1))
		if err != nil {
			return form, names, err
		}
		if len(data) > maxUpload {
			return form, names, picture.ErrTooLarge
		}
		name, err := s.Pictures.SavePage(data)
		if err != nil {
			s.Logger.Info("rejected a photo", "bytes", len(data), "err", err)
			return form, names, err
		}
		names = append(names, name)
	}
}

// photoProblem says what is wrong with photos that arrived.
func (s *server) photoProblem(err error) (message string, status int) {
	var tooBig *http.MaxBytesError
	switch {
	case errors.Is(err, errManyPhotos):
		return "error_photos_many", http.StatusUnprocessableEntity
	case errors.As(err, &tooBig), errors.Is(err, picture.ErrTooLarge):
		return "error_picture_size", http.StatusRequestEntityTooLarge
	case errors.Is(err, picture.ErrFormat):
		return "error_picture_type", http.StatusUnsupportedMediaType
	case errors.Is(err, picture.ErrMissing):
		return "error_cover_gone", http.StatusUnprocessableEntity
	}
	s.Logger.Warn("receiving photos", "err", err)
	return "cover_failed", http.StatusBadRequest
}

// isMultipart reports whether a form came the way that can hold files.
func isMultipart(r *http.Request) bool {
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return kind == "multipart/form-data"
}
