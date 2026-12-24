package remoteimage // import "github.com/azorg/we/pkg/remoteimage"

Package remoteimage fetches images from public HTTP(S) URLs and returns bounded
PNG previews without contacting private or local addresses.

CONSTANTS

const (
	// MaxBytes is the maximum accepted input and encoded preview size.
	MaxBytes = 5 << 20
)

VARIABLES

var (
	// ErrTimeout reports that the image download or body read exceeded its time budget.
	ErrTimeout = errors.New("image download timed out")

	// ErrTooLarge reports an unsupported image format or exceeded size or dimension limits.
	ErrTooLarge = errors.New("unsupported image or dimensions")

	// ErrInvalidImage reports image data that could not be decoded.
	ErrInvalidImage = errors.New("invalid image")
)

TYPES

type Image struct {
	// PNG is the normalized PNG encoding of the image.
	PNG []byte

	// Width and Height are the pixel dimensions of the decoded image.
	Width int

	// Height is the height of the decoded image in pixels.
	Height int
}
    Image is a bounded, first-frame PNG preview of a fetched image.

func Fetch(ctx context.Context, rawURL string) (Image, error)
    Fetch downloads rawURL and returns a bounded PNG preview of its first frame.
    Only public HTTP(S) addresses are contacted; credentials, cookies, proxies,
    referrers, private-network targets and HTTPS downgrades are rejected.

