// Vikunja is a to-do list application to facilitate your life.
// Copyright 2018-present Vikunja and contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

// applyDatabaseURL configures a PostgreSQL connection from DATABASE_URL, the
// variable hosting platforms (here: Goaltend) inject for a managed database.
// Explicit VIKUNJA_DATABASE_* settings and config file values still win for
// any field they set, except the type, which a postgres URL always selects.
func applyDatabaseURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("DATABASE_URL is not a valid URL")
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return fmt.Errorf("DATABASE_URL must be a postgres:// URL, got scheme %q", u.Scheme)
	}
	DatabaseType.Set("postgres")
	setIfUnset := func(k Key, envName, v string) {
		if v == "" || os.Getenv(envName) != "" {
			return
		}
		k.Set(v)
	}
	setIfUnset(DatabaseHost, "VIKUNJA_DATABASE_HOST", u.Host)
	setIfUnset(DatabaseDatabase, "VIKUNJA_DATABASE_DATABASE", strings.TrimPrefix(u.Path, "/"))
	if u.User != nil {
		setIfUnset(DatabaseUser, "VIKUNJA_DATABASE_USER", u.User.Username())
		if p, ok := u.User.Password(); ok {
			setIfUnset(DatabasePassword, "VIKUNJA_DATABASE_PASSWORD", p)
		}
	}
	setIfUnset(DatabaseSslMode, "VIKUNJA_DATABASE_SSLMODE", u.Query().Get("sslmode"))
	return nil
}
