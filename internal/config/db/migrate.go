package db

import (
	"errors"

	"github.com/anatoliin/url-shortener/migrations"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

func Migrate(dbDSN string) (resultErr error) {
	source, err := iofs.New(migrations.Files, ".")
	if err != nil {
		return err
	}

	m, err := migrate.NewWithSourceInstance("iofs", source, dbDSN)
	if err != nil {
		return err
	}
	defer func() {
		sourceErr, dbErr := m.Close()
		resultErr = errors.Join(resultErr, sourceErr, dbErr)
	}()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return nil
}
