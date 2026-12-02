package sqlite

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/forceu/gokapi/internal/models"
)

// This extension deliberately does not change the upstream schema version.
func (p DatabaseProvider) initTotp() error {
	_, err := p.sqliteDb.Exec("CREATE TABLE IF NOT EXISTS ForkTotp (UserId INTEGER PRIMARY KEY, Revision TEXT NOT NULL, Data BLOB NOT NULL)")
	return err
}

func (p DatabaseProvider) GetTotp(userId int) (models.TotpCredential, error) {
	var state models.TotpCredential
	var revision string
	var data []byte
	err := p.sqliteDb.QueryRow("SELECT Revision, Data FROM ForkTotp WHERE UserId = ?", userId).Scan(&revision, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return models.TotpCredential{}, err
	}
	if revision == "" || state.Revision != revision || state.Generation == "" {
		return models.TotpCredential{}, errors.New("invalid TOTP record")
	}
	return state, nil
}

func (p DatabaseProvider) CompareAndSwapTotp(userId int, previousRevision string, next models.TotpCredential) (bool, error) {
	if next.Revision == "" || next.Generation == "" {
		return false, errors.New("invalid TOTP revision")
	}
	data, err := json.Marshal(next)
	if err != nil {
		return false, err
	}
	var result sql.Result
	if previousRevision == "" {
		result, err = p.sqliteDb.Exec("INSERT OR IGNORE INTO ForkTotp (UserId, Revision, Data) SELECT Id, ?, ? FROM Users WHERE Id = ?", next.Revision, data, userId)
	} else {
		result, err = p.sqliteDb.Exec("UPDATE ForkTotp SET Revision = ?, Data = ? WHERE UserId = ? AND Revision = ? AND EXISTS (SELECT 1 FROM Users WHERE Id = ?)", next.Revision, data, userId, previousRevision, userId)
	}
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

func (p DatabaseProvider) DeleteTotp(userId int) error {
	_, err := p.sqliteDb.Exec("DELETE FROM ForkTotp WHERE UserId = ?", userId)
	return err
}
