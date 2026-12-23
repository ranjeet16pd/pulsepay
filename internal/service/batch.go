package service

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"pulsepay/internal/apperr"
	"pulsepay/internal/model"
)

func (s *Service) CreateBatch(ctx context.Context, tenantID, filename, filePath string, rowsTotal int) (model.Batch, error) {
	if tenantID == "" || filename == "" || filePath == "" {
		return model.Batch{}, apperr.BadRequest("tenant_id, filename and file_path are required")
	}
	ok, err := s.repo.TenantExists(ctx, tenantID)
	if err != nil {
		return model.Batch{}, err
	}
	if !ok {
		return model.Batch{}, apperr.NotFound("tenant not found")
	}
	return s.repo.CreateBatch(ctx, tenantID, filename, filePath, rowsTotal)
}

func (s *Service) GetBatch(ctx context.Context, id string) (model.Batch, error) {
	b, err := s.repo.GetBatch(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, apperr.NotFound("batch not found")
	}
	return b, err
}

func (s *Service) BatchErrors(ctx context.Context, batchID string, fn func(model.BatchError) error) error {
	if _, err := s.GetBatch(ctx, batchID); err != nil {
		return err
	}
	return s.repo.BatchErrors(ctx, batchID, fn)
}
