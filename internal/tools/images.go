package tools

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/lwlee2608/discord-mcp/internal/discord"
)

const (
	maxImages     = 10
	maxImageBytes = 10 << 20
)

var imageExts = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

func loadImages(paths []string) ([]discord.File, error) {
	if len(paths) > maxImages {
		return nil, fmt.Errorf("%d images; Discord takes up to %d in one message", len(paths), maxImages)
	}
	files := make([]discord.File, 0, len(paths))
	total := 0
	for _, path := range paths {
		data, err := readImage(path, maxImageBytes-total)
		if err != nil {
			return nil, err
		}
		total += len(data)
		files = append(files, discord.File{Name: imageName(path, data), Data: data})
	}
	return files, nil
}

func readImage(path string, budget int) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("image %q is not an absolute path", path)
	}
	if info, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("image %q: %w", path, err)
	} else if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("image %q is not a file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("image %q: %w", path, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("image %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("image %q is not a file", path)
	}
	if info.Size() > int64(budget) {
		return nil, fmt.Errorf("images are over %d MB in total", maxImageBytes>>20)
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(budget)+1))
	if err != nil {
		return nil, fmt.Errorf("image %q: %w", path, err)
	}
	if len(data) > budget {
		return nil, fmt.Errorf("images are over %d MB in total", maxImageBytes>>20)
	}
	if _, ok := imageExts[http.DetectContentType(data)]; !ok {
		return nil, fmt.Errorf("%q is not a PNG, JPEG, GIF, or WebP image", path)
	}
	return data, nil
}

func imageName(path string, data []byte) string {
	ext := imageExts[http.DetectContentType(data)]
	name := filepath.Base(path)
	if strings.EqualFold(filepath.Ext(name), ext) || (ext == ".jpg" && strings.EqualFold(filepath.Ext(name), ".jpeg")) {
		return name
	}
	return strings.TrimSuffix(name, filepath.Ext(name)) + ext
}
