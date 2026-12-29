package postgres

import (
	"context"
	"errors"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	organizationsmodel "github.com/brawler2011/gate/backend/internal/organizations/model"
	sqlc "github.com/brawler2011/gate/backend/internal/postgres/sqlc"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/jackc/pgx/v5"
)

func (r *OrganizationsRepo) CreateContestFolder(ctx context.Context, orgID uuid.UUID, parentID *uuid.UUID, title string) (*organizationsmodel.ContestFolder, error) {
	row, err := r.q.CreateContestFolder(ctx, sqlc.CreateContestFolderParams{
		ID:             uuid.New(),
		OrganizationID: orgID,
		ParentID:       parentID,
		Title:          title,
	})
	if err != nil {
		return nil, dbError("create contest folder", err)
	}
	return mapContestFolder(row, []organizationsmodel.ContestFolderTeam{}), nil
}

func (r *OrganizationsRepo) GetContestFolderByID(ctx context.Context, id uuid.UUID) (*organizationsmodel.ContestFolder, error) {
	row, err := r.q.GetContestFolderByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, pkg.Wrap(pkg.ErrNotFound, err, "contest folder not found")
		}
		return nil, dbError("get contest folder", err)
	}
	return mapContestFolder(row, []organizationsmodel.ContestFolderTeam{}), nil
}

func (r *OrganizationsRepo) ListContestFolders(ctx context.Context, a access.OrganizationAccess, orgID uuid.UUID) ([]organizationsmodel.ContestFolder, error) {
	rows, err := r.q.ListContestFoldersByOrganization(ctx, sqlc.ListContestFoldersByOrganizationParams{
		OrganizationID: orgID,
		ViewerID:       a.Actor.Id,
		All:            a.Can(accessmodel.OrganizationListAllFolders),
	})
	if err != nil {
		return nil, dbError("list contest folders", err)
	}
	teamRows, err := r.q.ListContestFolderTeamsByOrganization(ctx, orgID)
	if err != nil {
		return nil, dbError("list contest folder teams", err)
	}
	teamsByFolder := make(map[uuid.UUID][]organizationsmodel.ContestFolderTeam)
	for _, tr := range teamRows {
		teamsByFolder[tr.FolderID] = append(teamsByFolder[tr.FolderID], organizationsmodel.ContestFolderTeam{
			TeamID:       tr.TeamID,
			TeamName:     tr.TeamName,
			TeamSlug:     tr.TeamSlug,
			TeamArchived: tr.TeamArchived,
			Role:         accessmodel.ContestRole(tr.Role),
		})
	}
	result := make([]organizationsmodel.ContestFolder, len(rows))
	for i, row := range rows {
		teams := teamsByFolder[row.ID]
		if teams == nil {
			teams = []organizationsmodel.ContestFolderTeam{}
		}
		result[i] = *mapContestFolder(row, teams)
	}
	return result, nil
}

func (r *OrganizationsRepo) UpdateContestFolder(ctx context.Context, id uuid.UUID, title *string, archived *bool) error {
	if err := r.q.UpdateContestFolder(ctx, sqlc.UpdateContestFolderParams{
		ID:       id,
		Title:    title,
		Archived: archived,
	}); err != nil {
		return dbError("update contest folder", err)
	}
	return nil
}

func (r *OrganizationsRepo) ArchiveChildContestFolders(ctx context.Context, parentID uuid.UUID, archived bool) error {
	if err := r.q.ArchiveChildContestFolders(ctx, sqlc.ArchiveChildContestFoldersParams{
		ParentID: &parentID,
		Archived: archived,
	}); err != nil {
		return dbError("archive child contest folders", err)
	}
	return nil
}

func (r *OrganizationsRepo) ArchiveContestFolderTeams(ctx context.Context, folderID uuid.UUID, archived bool) error {
	if err := r.q.ArchiveContestFolderTeams(ctx, sqlc.ArchiveContestFolderTeamsParams{
		ID:       folderID,
		Archived: archived,
	}); err != nil {
		return dbError("archive contest folder teams", err)
	}
	return nil
}

func (r *OrganizationsRepo) DeleteContestFolder(ctx context.Context, id uuid.UUID) error {
	if err := r.q.DeleteContestFolder(ctx, id); err != nil {
		return dbError("delete contest folder", err)
	}
	return nil
}

func (r *OrganizationsRepo) AddContestFolderTeam(ctx context.Context, folderID, teamID, orgID uuid.UUID, role accessmodel.ContestRole) error {
	if err := r.q.AddContestFolderTeam(ctx, sqlc.AddContestFolderTeamParams{
		FolderID:       folderID,
		TeamID:         teamID,
		OrganizationID: orgID,
		Role:           role,
	}); err != nil {
		return dbError("add contest folder team", err)
	}
	return nil
}

func (r *OrganizationsRepo) RemoveContestFolderTeam(ctx context.Context, folderID, teamID uuid.UUID) error {
	affected, err := r.q.RemoveContestFolderTeam(ctx, sqlc.RemoveContestFolderTeamParams{
		FolderID: folderID,
		TeamID:   teamID,
	})
	if err != nil {
		return dbError("remove contest folder team", err)
	}
	if affected == 0 {
		return pkg.Wrap(pkg.ErrNotFound, nil, "contest folder team not found")
	}
	return nil
}

func mapContestFolder(f sqlc.ContestFolder, teams []organizationsmodel.ContestFolderTeam) *organizationsmodel.ContestFolder {
	return &organizationsmodel.ContestFolder{
		ID:             f.ID,
		OrganizationID: f.OrganizationID,
		ParentID:       f.ParentID,
		Title:          f.Title,
		Archived:       f.Archived,
		Teams:          teams,
		CreatedAt:      f.CreatedAt,
		UpdatedAt:      f.UpdatedAt,
	}
}
