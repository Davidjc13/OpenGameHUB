package application

import (
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// CollectionUseCase manages user-defined library collections and game memberships.
type CollectionUseCase struct {
	repo CollectionRepository
}

func NewCollectionUseCase(repo CollectionRepository) *CollectionUseCase {
	return &CollectionUseCase{repo: repo}
}

func (u *CollectionUseCase) List() ([]domain.UserCollection, error) {
	if u.repo == nil {
		return nil, ErrNotConfigured
	}
	return u.repo.GetAllCollections()
}

func (u *CollectionUseCase) Create(name string) (domain.UserCollection, error) {
	if u.repo == nil {
		return domain.UserCollection{}, ErrNotConfigured
	}
	clean := strings.TrimSpace(name)
	if clean == "" {
		return domain.UserCollection{}, ErrInvalidInput
	}
	return u.repo.CreateCollection(clean)
}

func (u *CollectionUseCase) Rename(id, newName string) error {
	if u.repo == nil {
		return ErrNotConfigured
	}
	cleanName := strings.TrimSpace(newName)
	if strings.TrimSpace(id) == "" || cleanName == "" {
		return ErrInvalidInput
	}
	return u.repo.RenameCollection(id, cleanName)
}

func (u *CollectionUseCase) Delete(id string) error {
	if u.repo == nil {
		return ErrNotConfigured
	}
	if strings.TrimSpace(id) == "" {
		return ErrInvalidInput
	}
	return u.repo.DeleteCollection(id)
}

// Memberships returns gameID -> slice of collectionIDs.
func (u *CollectionUseCase) Memberships() (map[string][]string, error) {
	if u.repo == nil {
		return nil, ErrNotConfigured
	}
	return u.repo.GetAllCollectionMemberships()
}

// MembershipSet returns gameID -> set(collectionID) for O(1) membership lookups.
func (u *CollectionUseCase) MembershipSet() (map[string]map[string]struct{}, error) {
	raw, err := u.Memberships()
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]struct{}, len(raw))
	for gameID, colIDs := range raw {
		set := make(map[string]struct{}, len(colIDs))
		for _, cid := range colIDs {
			set[cid] = struct{}{}
		}
		out[gameID] = set
	}
	return out, nil
}

func (u *CollectionUseCase) SetMembership(gameID, collectionID string, member bool) error {
	if u.repo == nil {
		return ErrNotConfigured
	}
	if strings.TrimSpace(gameID) == "" || strings.TrimSpace(collectionID) == "" {
		return ErrInvalidInput
	}
	return u.repo.SetGameInCollection(gameID, collectionID, member)
}
