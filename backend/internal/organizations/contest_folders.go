package organizations

import (
	"context"
	"fmt"
	"strings"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	organizationsmodel "github.com/brawler2011/gate/backend/internal/organizations/model"
	"github.com/brawler2011/gate/backend/pkg"
)

func (uc *OrganizationsUseCase) ListContestFolders(ctx context.Context, orgLogin string) ([]organizationsmodel.ContestFolder, error) {
	org, err := uc.repo.GetOrganizationByLogin(ctx, orgLogin)
	if err != nil {
		return nil, err
	}
	a, err := access.Organization(ctx, uc.access, org.ID, accessmodel.OrganizationView)
	if err != nil {
		return nil, err
	}
	return uc.repo.ListContestFolders(ctx, org.ID, a.Can(accessmodel.OrganizationCreate) || a.Actor.OrganizationKey != nil)
}

func (uc *OrganizationsUseCase) CreateContestFolder(ctx context.Context, orgLogin string, input organizationsmodel.CreateContestFolderInput) (uuid.UUID, error) {
	org, err := uc.repo.GetOrganizationByLogin(ctx, orgLogin)
	if err != nil {
		return uuid.Nil(), err
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return uuid.Nil(), pkg.AtField("/title", pkg.Invalid(pkg.ErrRequired, "title is required", nil))
	}
	var createdID uuid.UUID
	err = access.WithinOrganization(ctx, uc.transactor, org.ID, accessmodel.OrganizationCreate, func(tx OrganizationTxStore, a access.OrganizationAccess) error {
		var parentTitle string
		if input.ParentID != nil {
			parent, err := tx.GetContestFolderByID(ctx, *input.ParentID)
			if err != nil {
				return err
			}
			if parent.OrganizationID != org.ID {
				return pkg.Wrap(pkg.ErrNotFound, nil, "parent folder not found")
			}
			if parent.ParentID != nil {
				return pkg.AtField("/parent_id", pkg.Wrap(pkg.ErrInvalid, nil, "contest folders support at most 2 levels"))
			}
			parentTitle = parent.Title
		}
		folder, err := tx.CreateContestFolder(ctx, org.ID, input.ParentID, title)
		if err != nil {
			return err
		}
		createdID = folder.ID
		if input.CreateTeam {
			teamName := title
			if parentTitle != "" {
				teamName = parentTitle + " — " + title
			}
			slug := fmt.Sprintf("folder-%s", folder.ID.String()[:8])
			team, err := tx.CreateTeam(ctx, &organizationsmodel.CreateTeamInput{
				OrganizationID: org.ID,
				Name:           teamName,
				Slug:           slug,
			})
			if err != nil {
				return err
			}
			if err := tx.AddTeamMember(ctx, team.ID, a.Actor.Id, accessmodel.TeamMaintainer); err != nil {
				return err
			}
			if err := tx.AddContestFolderTeam(ctx, folder.ID, team.ID, org.ID, accessmodel.ContestParticipant); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return uuid.Nil(), err
	}
	return createdID, nil
}

func (uc *OrganizationsUseCase) UpdateContestFolder(ctx context.Context, orgLogin string, folderID uuid.UUID, input organizationsmodel.UpdateContestFolderInput) error {
	org, err := uc.repo.GetOrganizationByLogin(ctx, orgLogin)
	if err != nil {
		return err
	}
	var title *string
	if input.Title != nil {
		trimmed := strings.TrimSpace(*input.Title)
		if trimmed == "" {
			return pkg.AtField("/title", pkg.Invalid(pkg.ErrRequired, "title cannot be empty", nil))
		}
		title = &trimmed
	}
	return access.WithinOrganization(ctx, uc.transactor, org.ID, accessmodel.OrganizationManage, func(tx OrganizationTxStore, _ access.OrganizationAccess) error {
		folder, err := tx.GetContestFolderByID(ctx, folderID)
		if err != nil {
			return err
		}
		if folder.OrganizationID != org.ID {
			return pkg.Wrap(pkg.ErrNotFound, nil, "contest folder not found")
		}
		if err := tx.UpdateContestFolder(ctx, folderID, title, input.Archived); err != nil {
			return err
		}
		if input.Archived != nil {
			if err := tx.ArchiveChildContestFolders(ctx, folderID, *input.Archived); err != nil {
				return err
			}
			if input.ArchiveTeams {
				if err := tx.ArchiveContestFolderTeams(ctx, folderID, *input.Archived); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (uc *OrganizationsUseCase) DeleteContestFolder(ctx context.Context, orgLogin string, folderID uuid.UUID) error {
	org, err := uc.repo.GetOrganizationByLogin(ctx, orgLogin)
	if err != nil {
		return err
	}
	return access.WithinOrganization(ctx, uc.transactor, org.ID, accessmodel.OrganizationManage, func(tx OrganizationTxStore, _ access.OrganizationAccess) error {
		folder, err := tx.GetContestFolderByID(ctx, folderID)
		if err != nil {
			return err
		}
		if folder.OrganizationID != org.ID {
			return pkg.Wrap(pkg.ErrNotFound, nil, "contest folder not found")
		}
		return tx.DeleteContestFolder(ctx, folderID)
	})
}

func (uc *OrganizationsUseCase) AddContestFolderTeam(ctx context.Context, orgLogin string, folderID, teamID uuid.UUID, role accessmodel.ContestRole) error {
	if role != accessmodel.ContestParticipant && role != accessmodel.ContestModerator {
		return pkg.AtField("/role", pkg.Wrap(pkg.ErrInvalid, nil, "role must be participant or moderator"))
	}
	org, err := uc.repo.GetOrganizationByLogin(ctx, orgLogin)
	if err != nil {
		return err
	}
	return access.WithinOrganization(ctx, uc.transactor, org.ID, accessmodel.OrganizationManage, func(tx OrganizationTxStore, _ access.OrganizationAccess) error {
		folder, err := tx.GetContestFolderByID(ctx, folderID)
		if err != nil {
			return err
		}
		if folder.OrganizationID != org.ID {
			return pkg.Wrap(pkg.ErrNotFound, nil, "contest folder not found")
		}
		return tx.AddContestFolderTeam(ctx, folderID, teamID, org.ID, role)
	})
}

func (uc *OrganizationsUseCase) RemoveContestFolderTeam(ctx context.Context, orgLogin string, folderID, teamID uuid.UUID) error {
	org, err := uc.repo.GetOrganizationByLogin(ctx, orgLogin)
	if err != nil {
		return err
	}
	return access.WithinOrganization(ctx, uc.transactor, org.ID, accessmodel.OrganizationManage, func(tx OrganizationTxStore, _ access.OrganizationAccess) error {
		folder, err := tx.GetContestFolderByID(ctx, folderID)
		if err != nil {
			return err
		}
		if folder.OrganizationID != org.ID {
			return pkg.Wrap(pkg.ErrNotFound, nil, "contest folder not found")
		}
		return tx.RemoveContestFolderTeam(ctx, folderID, teamID)
	})
}
