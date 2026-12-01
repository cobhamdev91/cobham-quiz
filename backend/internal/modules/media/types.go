// Package media manages validated quiz media uploads and public streaming via MinIO.
package media

import (
	"time"

	"github.com/google/uuid"
)

// MaxUploadBytes bounds individual media uploads to 10 MiB.
const MaxUploadBytes int64 = 10 << 20

// MediaAsset describes a validated uploaded media asset and its canonical streaming path.
type MediaAsset struct {
	ID          uuid.UUID  `json:"id"`
	UploaderID  *uuid.UUID `json:"uploaderId,omitempty"`
	ContentType string     `json:"contentType"`
	SizeBytes   int64      `json:"sizeBytes"`
	URL         string     `json:"url"`
	CreatedAt   time.Time  `json:"createdAt"`
}

// UploadResponse wraps an uploaded MediaAsset returned by POST /media/upload.
type UploadResponse struct {
	Asset MediaAsset `json:"asset"`
}
