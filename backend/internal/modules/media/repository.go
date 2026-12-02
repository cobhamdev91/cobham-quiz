package media

import (
	"context"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
)

// Repository defines metadata persistence operations required by media.Service.
type Repository interface {
	// CreateMediaAsset records uploaded media asset metadata in PostgreSQL.
	CreateMediaAsset(ctx context.Context, arg sqlcgen.CreateMediaAssetParams) (sqlcgen.MediaAsset, error)
	// GetMediaAssetByID resolves media asset metadata by UUID.
	GetMediaAssetByID(ctx context.Context, id uuid.UUID) (sqlcgen.MediaAsset, error)
}
