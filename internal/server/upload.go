package server

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/video"
)

const (
	// An upload may take long, but not stand still.
	uploadTime  = time.Hour
	uploadPause = time.Minute
	// maxUploads at the same time, so that nobody fills the disk.
	maxUploads = 2
	// form is the room for everything in the request but the video.
	formRoom = 1 << 20
)

// Videos is what the server needs from the videos folder.
type Videos interface {
	Save(r io.Reader) (name string, err error)
	Remove(name string) error
	Room(size int64) error
	// Temp keeps a file only until it is closed.
	Temp(r io.Reader, limit int64) (file *os.File, size int64, err error)
}

// handleVideoPage offers to upload a video for a link.
func (s *server) handleVideoPage(w http.ResponseWriter, r *http.Request) {
	i := s.getImport(w, r)
	if i == nil || closed(w, r, i) {
		return
	}
	s.render(w, http.StatusOK, "video", s.videoPage(r, i))
}

func (s *server) videoPage(r *http.Request, i *store.Import) videoPage {
	return videoPage{page: s.page(r, "review", s.tr().T("video_title")), uploadView: uploadView{Action: importAddress(i.ID) + "/video", Limit: video.Limit},
		ID: i.ID, Title: i.Title, SourceURL: i.SourceURL, ImportsOff: s.Wake == nil}
}

// handleVideo takes a video for a link that could not be imported by itself.
func (s *server) handleVideo(w http.ResponseWriter, r *http.Request) {
	i := s.getImport(w, r)
	if i == nil {
		return
	}
	name, message, status := "", "error_video_working", http.StatusConflict
	switch {
	case i.RecipeID != 0:
		message = "error_draft_saved"
	case i.TrashedID != 0:
		message = "error_link_known"
	case i.Status != store.Working:
		name, message, status = s.receiveVideo(w, r)
	}
	if message == "" {
		// The video is here. A phone that goes to sleep now doesn't stop it.
		err := s.Store.StartUpload(context.WithoutCancel(r.Context()), i.ID, name, s.Now())
		if err == nil {
			s.Logger.Info("video uploaded", "import", i.ID)
			s.wake()
			toReview(w, r, i.ID, "started")
			return
		}
		s.dropVideo(name)
		if !errors.Is(err, store.ErrNotFound) {
			s.fail(w, "saving upload", err)
			return
		}
		// It started or was saved in the meantime.
		message, status = "error_video_working", http.StatusConflict
		if i, err := s.Store.GetImport(r.Context(), i.ID); err == nil && i.RecipeID != 0 {
			message = "error_draft_saved"
		}
	}
	p := s.videoPage(r, i)
	s.uploadError(w, r, "video", message, status, func(text string) any { p.Error = text; return p })
}

// handleNewVideo takes a video without a link, from the "Add" page.
func (s *server) handleNewVideo(w http.ResponseWriter, r *http.Request) {
	name, message, status := s.receiveVideo(w, r)
	if message != "" {
		p := s.addPage(r)
		s.uploadError(w, r, "add", message, status, func(text string) any { p.Error = text; return p })
		return
	}
	id, _, err := s.Store.AddImport(context.WithoutCancel(r.Context()), store.NewImport{Video: name}, s.Now())
	if err != nil {
		s.dropVideo(name)
		s.fail(w, "saving upload", err)
		return
	}
	s.Logger.Info("video uploaded", "import", id)
	s.wake()
	toReview(w, r, id, "added")
}

func (s *server) dropVideo(name string) {
	if err := s.Videos.Remove(name); err != nil {
		s.Logger.Error("deleting an upload", "err", err)
	}
}

// uploadError answers our script with the plain words, and a form that was
// sent without it with the page.
func (s *server) uploadError(w http.ResponseWriter, r *http.Request, template, message string, status int, page func(string) any) {
	text := s.tr().T(message)
	if r.Header.Get("Accept") == "text/plain" {
		http.Error(w, text, status)
		return
	}
	s.render(w, status, template, page(text))
}

// receiveVideo writes the uploaded video to the disk while it arrives.
// message is the translation of what is wrong, or "".
func (s *server) receiveVideo(w http.ResponseWriter, r *http.Request) (name, message string, status int) {
	if s.Wake == nil {
		return "", "imports_off", http.StatusConflict
	}
	select {
	case s.uploads <- struct{}{}:
		defer func() { <-s.uploads }()
	default:
		return "", "error_video_busy", http.StatusServiceUnavailable
	}
	err := s.receive(w, r, "video", video.Limit, func(part io.Reader) (err error) {
		name, err = s.Videos.Save(part)
		return err
	})
	if err != nil {
		return s.uploadProblem(err)
	}
	return name, "", 0
}

// receive hands the uploaded file in the given field to save while it
// arrives. The error is io.EOF if there is no file.
func (s *server) receive(w http.ResponseWriter, r *http.Request, field string, limit int64, save func(io.Reader) error) error {
	if r.ContentLength > limit+formRoom {
		return video.ErrTooLarge
	}
	if err := s.Videos.Room(max(r.ContentLength, 0)); err != nil {
		return err
	}

	// The server's own time limits fit pages, not 200 MB over weak Wi-Fi.
	rc := http.NewResponseController(w)
	end := time.Now().Add(uploadTime)
	_ = rc.SetWriteDeadline(end.Add(time.Minute))
	r.Body = http.MaxBytesReader(w, &patient{body: r.Body, rc: rc, end: end}, limit+formRoom)
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	parts, err := r.MultipartReader()
	if err != nil || kind != "multipart/form-data" {
		return io.EOF
	}
	for {
		part, err := parts.NextPart()
		if err != nil {
			return err
		}
		if part.FormName() != field || part.FileName() == "" {
			continue
		}
		// The name and type that the phone gives are not used for anything.
		return save(part)
	}
}

func (s *server) uploadProblem(err error) (name, message string, status int) {
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig), errors.Is(err, video.ErrTooLarge):
		return "", "reason_video_large", http.StatusRequestEntityTooLarge
	case errors.Is(err, video.ErrFormat):
		return "", "error_video_type", http.StatusUnsupportedMediaType
	case errors.Is(err, video.ErrNoSpace):
		s.Logger.Error("no room for an upload")
		return "", "reason_no_space", http.StatusInsufficientStorage
	case errors.Is(err, io.EOF):
		return "", "error_video_none", http.StatusBadRequest
	}
	s.Logger.Warn("upload failed", "err", strings.TrimSpace(err.Error()))
	return "", "error_video_failed", http.StatusBadRequest
}

// patient gives a slow sender time, as long as something keeps coming.
type patient struct {
	body io.ReadCloser
	rc   *http.ResponseController
	end  time.Time
}

func (p *patient) Read(b []byte) (int, error) {
	next := time.Now().Add(uploadPause)
	if next.After(p.end) {
		next = p.end
	}
	_ = p.rc.SetReadDeadline(next)
	return p.body.Read(b)
}

func (p *patient) Close() error { return p.body.Close() }
