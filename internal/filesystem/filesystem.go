package filesystem

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gen2brain/go-fitz"
	"github.com/nwaples/rardecode/v2"
	"golang.org/x/image/draw"
)

const defaultThumbnailQuality = 75

type Options struct {
	ThumbnailsEnabled bool
	ThumbnailMaxWidth int
	ThumbnailQuality  int
}

func (o Options) withDefaults() Options {
	if o.ThumbnailMaxWidth <= 0 {
		o.ThumbnailMaxWidth = 300
	}
	if o.ThumbnailQuality <= 0 {
		o.ThumbnailQuality = defaultThumbnailQuality
	}
	return o
}

type Entry struct {
	thumbnailPath string
	path          string
	isDir         bool
	opts          Options
}

func NewEntry(path string, opts Options) (Entry, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Entry{}, err
	}

	e := Entry{
		path:  path,
		isDir: info.IsDir(),
		opts:  opts.withDefaults(),
	}
	e.setThumbnail()

	return e, nil
}

func (e Entry) Path() string { return e.path }

func (e Entry) Name() string { return filepath.Base(e.path) }

func (e Entry) IsDir() bool { return e.isDir }

func (e Entry) ThumbnailPath() string { return e.thumbnailPath }

func isSupportedImageExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg":
		return true
	default:
		return false
	}
}

func isSupportedBookExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".cbr", ".cbz", ".pdf":
		return true
	default:
		return false
	}
}

func (e *Entry) setThumbnail() {
	e.thumbnailPath = ""
	if !e.opts.ThumbnailsEnabled {
		return
	}

	if !e.isDir {
		ext := strings.ToLower(filepath.Ext(e.path))
		if isSupportedImageExt(ext) || isSupportedBookExt(ext) {
			e.thumbnailPath = e.path
		}
		return
	}

	dirContents, err := os.ReadDir(e.path)
	if err != nil {
		return
	}

	var images []string
	var books []string

	for _, item := range dirContents {
		if item.IsDir() {
			continue
		}

		name := item.Name()
		ext := strings.ToLower(filepath.Ext(name))
		fullPath := filepath.Join(e.path, name)

		switch {
		case isSupportedImageExt(ext):
			images = append(images, fullPath)
		case isSupportedBookExt(ext):
			books = append(books, fullPath)
		}
	}

	sort.Strings(images)
	sort.Strings(books)

	if len(images) > 0 {
		e.thumbnailPath = images[0]
		return
	}
	if len(books) > 0 {
		e.thumbnailPath = books[0]
	}
}

func (e Entry) List() ([]Entry, error) {
	if !e.isDir {
		return nil, os.ErrInvalid
	}

	items, err := os.ReadDir(e.path)
	if err != nil {
		return nil, err
	}

	result := make([]Entry, 0, len(items))
	for _, item := range items {
		newItem := Entry{
			path:  filepath.Join(e.path, item.Name()),
			isDir: item.IsDir(),
			opts:  e.opts,
		}
		newItem.setThumbnail()
		result = append(result, newItem)
	}

	return result, nil
}

func (e Entry) Open() (*os.File, error) {
	if e.isDir {
		return nil, os.ErrInvalid
	}
	return os.Open(e.path)
}

func thumbnailFromPDF(path string, quality int) ([]byte, error) {
	doc, err := fitz.New(path)
	if err != nil {
		return nil, err
	}
	defer doc.Close()

	img, err := doc.Image(0)
	if err != nil {
		return nil, err
	}

	return encodeJPEG(img, quality)
}

func thumbnailFromCBZ(path string) ([]byte, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()

	for _, f := range z.File {
		if !isSupportedImageExt(filepath.Ext(f.Name)) {
			continue
		}

		rc, err := f.Open()
		if err != nil {
			return nil, err
		}

		data, readErr := io.ReadAll(rc)
		closeErr := rc.Close()

		if readErr != nil {
			return nil, readErr
		}
		if closeErr != nil {
			return nil, closeErr
		}

		return data, nil
	}

	return nil, nil
}

func thumbnailFromCBR(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	r, err := rardecode.NewReader(f, "")
	if err != nil {
		return nil, err
	}

	for {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		if isSupportedImageExt(filepath.Ext(h.Name)) {
			return io.ReadAll(r)
		}
	}

	return nil, nil
}

func flattenToWhite(img image.Image) image.Image {
	b := img.Bounds()
	dst := image.NewRGBA(b)

	draw.Draw(dst, b, &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.Draw(dst, b, img, b.Min, draw.Over)

	return dst
}

func encodeJPEG(img image.Image, quality int) ([]byte, error) {
	var buf bytes.Buffer

	err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality})
	if err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func normalizeThumbnail(data []byte, maxWidth, quality int) ([]byte, error) {
	if len(data) == 0 {
		return nil, nil
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, nil
	}

	if w > maxWidth {
		newW := maxWidth
		newH := h * maxWidth / w
		dst := image.NewRGBA(image.Rect(0, 0, newW, newH))

		draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
		img = dst
	}

	img = flattenToWhite(img)
	return encodeJPEG(img, quality)
}

func (e Entry) thumbnailFromPath(path string) ([]byte, error) {
	if !e.opts.ThumbnailsEnabled {
		return nil, nil
	}

	var (
		data []byte
		err  error
	)

	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg":
		data, err = os.ReadFile(path)
	case ".pdf":
		data, err = thumbnailFromPDF(path, e.opts.ThumbnailQuality)
	case ".cbz":
		data, err = thumbnailFromCBZ(path)
	case ".cbr":
		data, err = thumbnailFromCBR(path)
	default:
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return normalizeThumbnail(data, e.opts.ThumbnailMaxWidth, e.opts.ThumbnailQuality)
}

func (e Entry) Thumbnail() ([]byte, error) {
	if !e.opts.ThumbnailsEnabled {
		return nil, nil
	}

	if !e.isDir {
		return e.thumbnailFromPath(e.path)
	}

	if e.thumbnailPath != "" {
		data, err := e.thumbnailFromPath(e.thumbnailPath)
		if err == nil && len(data) > 0 {
			return data, nil
		}
	}

	items, err := e.List()
	if err != nil {
		return nil, err
	}

	for _, item := range items {
		data, err := item.Thumbnail()
		if err == nil && len(data) > 0 {
			return data, nil
		}
	}

	return nil, nil
}