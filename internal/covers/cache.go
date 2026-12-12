package covers

import (
	"container/list"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	NormalizedWidth  = 600
	NormalizedHeight = 900
	JpegQuality      = 85
)

// DecodeThumbnail decodes an image file and scales it to fit within maxWidth x maxHeight
// using pure Go (zero GDI+/Skia unmanaged heap retention).
func DecodeThumbnail(path string, maxWidth, maxHeight int) (*image.RGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}

	return scaleCover(src, maxWidth, maxHeight), nil
}

// NormalizeToCacheFile crops/scales a cover to 600x900 JPEG, replacing C# System.Drawing.Common.
func NormalizeToCacheFile(srcPath, dstPath string) error {
	rgba, err := DecodeThumbnail(srcPath, NormalizedWidth, NormalizedHeight)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}

	tmp := dstPath + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err := jpeg.Encode(out, rgba, &jpeg.Options{Quality: JpegQuality}); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dstPath)
}

func scaleCover(src image.Image, targetW, targetH int) *image.RGBA {
	bounds := src.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return image.NewRGBA(image.Rect(0, 0, targetW, targetH))
	}

	// Center-crop to target aspect ratio before scaling
	targetAspect := float64(targetW) / float64(targetH)
	srcAspect := float64(srcW) / float64(srcH)

	cropRect := bounds
	if srcAspect > targetAspect {
		newW := int(float64(srcH) * targetAspect)
		dx := (srcW - newW) / 2
		cropRect = image.Rect(bounds.Min.X+dx, bounds.Min.Y, bounds.Min.X+dx+newW, bounds.Max.Y)
	} else if srcAspect < targetAspect {
		newH := int(float64(srcW) / targetAspect)
		dy := (srcH - newH) / 2
		cropRect = image.Rect(bounds.Min.X, bounds.Min.Y+dy, bounds.Max.X, bounds.Min.Y+dy+newH)
	}

	dst := image.NewRGBA(image.Rect(0, 0, targetW, targetH))
	draw.BiLinear.Scale(dst, dst.Bounds(), src, cropRect, draw.Over, nil)
	return dst
}

// LRUCache bounds decoded cover images in RAM strictly to maxEntries,
// preventing unbounded bitmap growth when paging through large libraries.
type LRUCache struct {
	mu         sync.Mutex
	maxEntries int
	ll         *list.List
	items      map[string]*list.Element
}

type lruEntry struct {
	key string
	img *image.RGBA
}

func NewLRUCache(maxEntries int) *LRUCache {
	if maxEntries <= 0 {
		maxEntries = 48
	}
	return &LRUCache{
		maxEntries: maxEntries,
		ll:         list.New(),
		items:      make(map[string]*list.Element, maxEntries),
	}
}

func (c *LRUCache) Get(key string) (*image.RGBA, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		c.ll.MoveToFront(el)
		return el.Value.(*lruEntry).img, true
	}
	return nil, false
}

func (c *LRUCache) Put(key string, img *image.RGBA) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		el.Value.(*lruEntry).img = img
		c.ll.MoveToFront(el)
		return
	}
	el := c.ll.PushFront(&lruEntry{key: key, img: img})
	c.items[key] = el
	for c.ll.Len() > c.maxEntries {
		back := c.ll.Back()
		if back == nil {
			break
		}
		c.ll.Remove(back)
		delete(c.items, back.Value.(*lruEntry).key)
	}
}

func (c *LRUCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ll.Len()
}

func (c *LRUCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ll.Init()
	clear(c.items)
}
