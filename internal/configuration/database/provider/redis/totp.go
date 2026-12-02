package redis

import (
	"encoding/json"
	"errors"
	"strconv"

	"github.com/forceu/gokapi/internal/models"
	redigo "github.com/gomodule/redigo/redis"
)

const prefixTotp = "fork:totp:"

func (p DatabaseProvider) GetTotp(userId int) (models.TotpCredential, error) {
	var state models.TotpCredential
	conn := p.pool.Get()
	defer conn.Close()
	values, err := redigo.Values(conn.Do("HMGET", p.dbPrefix+prefixTotp+strconv.Itoa(userId), "revision", "data"))
	if err != nil {
		return state, err
	}
	if len(values) != 2 {
		return state, errors.New("invalid TOTP record")
	}
	if values[0] == nil && values[1] == nil {
		return state, nil
	}
	revision, err := redigo.String(values[0], nil)
	if err != nil {
		return state, err
	}
	data, err := redigo.Bytes(values[1], nil)
	if err != nil {
		return state, err
	}
	if err = json.Unmarshal(data, &state); err != nil {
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
	script := redigo.NewScript(2, "if redis.call('EXISTS', KEYS[2]) == 0 then return 0 end; local revision = redis.call('HGET', KEYS[1], 'revision'); if (revision or '') ~= ARGV[1] then return 0 end; redis.call('HSET', KEYS[1], 'revision', ARGV[2], 'data', ARGV[3]); return 1")
	conn := p.pool.Get()
	defer conn.Close()
	id := strconv.Itoa(userId)
	count, err := redigo.Int(script.Do(conn, p.dbPrefix+prefixTotp+id, p.dbPrefix+prefixUsers+id, previousRevision, next.Revision, data))
	return count == 1, err
}

func (p DatabaseProvider) DeleteTotp(userId int) error {
	conn := p.pool.Get()
	defer conn.Close()
	_, err := conn.Do("DEL", p.dbPrefix+prefixTotp+strconv.Itoa(userId))
	return err
}
