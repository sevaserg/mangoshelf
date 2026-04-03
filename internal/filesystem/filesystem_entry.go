package filesystem_entry
import (
	"archive/zip"
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gen2brain/go-fitz"
	"github.com/nwaples/rardecode/v2"
	"golang.org/x/image/draw"
)

const (
	thumbnailMaxWidth = 300
	thumbnailQuality  = 75
)



type Entry struct {
	thumbnailPath string
	path          string
	isDir         bool
}

func NewEntry(path string) (Entry, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Entry{}, err
	}

	e := Entry{
		path:  path,
		isDir: info.IsDir(),
	}
	e.setThumbnail()

	return e, nil
}

func (e Entry) Path() string {
	return e.path
}

func (e Entry) Name() string {
	return filepath.Base(e.path)
}

func (e Entry) IsDir() bool {
	return e.isDir
}

func (e Entry) ThumbnailPath() string {
	return e.thumbnailPath
}

func (e *Entry) setThumbnail() {
	e.thumbnailPath = ""

	if !e.isDir {
		e.thumbnailPath = e.path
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

		switch ext {
		case ".png", ".jpg", ".jpeg":
			images = append(images, fullPath)
		case ".cbr", ".cbz", ".pdf":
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

func thumbnailFromPDF(path string) ([]byte, error) {
	doc, err := fitz.New(path)
	if err != nil {
		return nil, err
	}
	defer doc.Close()

	img, err := doc.Image(0)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	err = jpeg.Encode(&buf, img, nil)
	return buf.Bytes(), err
}

func thumbnailFromCBZ(path string) ([]byte, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()

	for _, f := range z.File {
		switch strings.ToLower(filepath.Ext(f.Name)) {
		case ".png", ".jpg", ".jpeg":
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()

			return io.ReadAll(rc)
		}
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

		switch strings.ToLower(filepath.Ext(h.Name)) {
		case ".png", ".jpg", ".jpeg":
			return io.ReadAll(r)
		}
	}

	return nil, nil
}

func encodeJPEG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer

	err := jpeg.Encode(
		&buf,
		img,
		&jpeg.Options{
			Quality: thumbnailQuality,
		},
	)

	if err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func normalizeThumbnail(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, nil
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	b := img.Bounds()
	w := b.Dx()
	h := b.Dy()

	if w > thumbnailMaxWidth {
		newW := thumbnailMaxWidth
		newH := h * thumbnailMaxWidth / w

		dst := image.NewRGBA(image.Rect(0, 0, newW, newH))

		draw.CatmullRom.Scale(
			dst,
			dst.Bounds(),
			img,
			b,
			draw.Over,
			nil,
		)

		img = dst
	}

	return encodeJPEG(img)
}

func (e Entry) Thumbnail() ([]byte, error) {
	if e.isDir {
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

	if e.thumbnailPath == "" {
		return nil, nil
	}

	var data []byte
	var err error

	switch strings.ToLower(filepath.Ext(e.thumbnailPath)) {
	case ".png", ".jpg", ".jpeg":
		data, err = os.ReadFile(e.thumbnailPath)
	case ".pdf":
		data, err = thumbnailFromPDF(e.thumbnailPath)
	case ".cbz":
		data, err = thumbnailFromCBZ(e.thumbnailPath)
	case ".cbr":
		data, err = thumbnailFromCBR(e.thumbnailPath)
	default:
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return normalizeThumbnail(data)
}