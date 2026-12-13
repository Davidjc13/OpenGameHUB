package storage

import (
	"database/sql"
	"strings"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

func (g *GameDatabase) GetUserCollections() ([]domain.UserCollection, error) {
	rows, err := g.db.Query(`
		SELECT id, name, sort_order
		FROM collections
		ORDER BY sort_order, name COLLATE NOCASE
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cols []domain.UserCollection
	for rows.Next() {
		var c domain.UserCollection
		if err := rows.Scan(&c.Id, &c.Name, &c.SortOrder); err != nil {
			return nil, err
		}
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

// GetAllCollections implements application.CollectionRepository.
func (g *GameDatabase) GetAllCollections() ([]domain.UserCollection, error) {
	return g.GetUserCollections()
}

func (g *GameDatabase) CreateCollection(name string) (domain.UserCollection, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var maxOrder sql.NullInt64
	_ = g.db.QueryRow("SELECT MAX(sort_order) FROM collections").Scan(&maxOrder)
	order := 0
	if maxOrder.Valid {
		order = int(maxOrder.Int64) + 1
	}

	col := domain.UserCollection{
		Id:        newUUIDHex(),
		Name:      strings.TrimSpace(name),
		SortOrder: order,
	}
	_, err := g.db.Exec(
		"INSERT INTO collections (id, name, sort_order, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
		col.Id, col.Name, col.SortOrder, now, now,
	)
	return col, err
}

func (g *GameDatabase) RenameCollection(id, name string) error {
	_, err := g.db.Exec(
		"UPDATE collections SET name = ?, updated_at = ? WHERE id = ?",
		strings.TrimSpace(name), time.Now().UTC().Format(time.RFC3339Nano), id,
	)
	return err
}

func (g *GameDatabase) DeleteCollection(id string) error {
	_, err := g.db.Exec("DELETE FROM collections WHERE id = ?", id)
	return err
}

func (g *GameDatabase) AddGameToCollection(collectionID, gameID string) error {
	_, err := g.db.Exec(
		"INSERT OR IGNORE INTO collection_games (collection_id, game_id, added_at) VALUES (?, ?, ?)",
		collectionID, gameID, time.Now().UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (g *GameDatabase) RemoveGameFromCollection(collectionID, gameID string) error {
	_, err := g.db.Exec(
		"DELETE FROM collection_games WHERE collection_id = ? AND game_id = ?",
		collectionID, gameID,
	)
	return err
}

// SetGameInCollection implements application.CollectionRepository.
func (g *GameDatabase) SetGameInCollection(gameID, collectionID string, member bool) error {
	if member {
		return g.AddGameToCollection(collectionID, gameID)
	}
	return g.RemoveGameFromCollection(collectionID, gameID)
}

func (g *GameDatabase) GetCollectionGameIDs(collectionID string) (map[string]struct{}, error) {
	rows, err := g.db.Query("SELECT game_id FROM collection_games WHERE collection_id = ?", collectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make(map[string]struct{})
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = struct{}{}
	}
	return ids, rows.Err()
}

func (g *GameDatabase) GetMembershipIndex() (map[string]map[string]struct{}, error) {
	rows, err := g.db.Query("SELECT collection_id, game_id FROM collection_games")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	idx := make(map[string]map[string]struct{})
	for rows.Next() {
		var colID, gameID string
		if err := rows.Scan(&colID, &gameID); err != nil {
			return nil, err
		}
		if idx[gameID] == nil {
			idx[gameID] = make(map[string]struct{})
		}
		idx[gameID][colID] = struct{}{}
	}
	return idx, rows.Err()
}

// GetAllCollectionMemberships returns gameID -> slice of collectionIDs (application.CollectionRepository).
func (g *GameDatabase) GetAllCollectionMemberships() (map[string][]string, error) {
	rows, err := g.db.Query("SELECT collection_id, game_id FROM collection_games ORDER BY game_id, collection_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string][]string)
	for rows.Next() {
		var colID, gameID string
		if err := rows.Scan(&colID, &gameID); err != nil {
			return nil, err
		}
		out[gameID] = append(out[gameID], colID)
	}
	return out, rows.Err()
}
