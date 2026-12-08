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

import "testing"

func TestApplyDatabaseURL(t *testing.T) {
	InitDefaultConfig()
	t.Setenv("VIKUNJA_DATABASE_SSLMODE", "")
	if err := applyDatabaseURL("postgres://app:s3cr%40t@db.internal:6543/tasks?sslmode=require"); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[Key]string{DatabaseType: "postgres", DatabaseHost: "db.internal:6543", DatabaseUser: "app", DatabasePassword: "s3cr@t", DatabaseDatabase: "tasks", DatabaseSslMode: "require"} {
		if got := k.GetString(); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}

	// Explicit VIKUNJA_DATABASE_* settings win.
	InitDefaultConfig()
	t.Setenv("VIKUNJA_DATABASE_HOST", "explicit:5432")
	DatabaseHost.Set("explicit:5432")
	if err := applyDatabaseURL("postgres://app@db.internal/tasks"); err != nil {
		t.Fatal(err)
	}
	if got := DatabaseHost.GetString(); got != "explicit:5432" {
		t.Errorf("explicit host overridden: %q", got)
	}

	if err := applyDatabaseURL("mysql://x@y/z"); err == nil {
		t.Error("non-postgres URL accepted")
	}
	if err := applyDatabaseURL("  "); err != nil {
		t.Errorf("empty URL: %v", err)
	}
}
