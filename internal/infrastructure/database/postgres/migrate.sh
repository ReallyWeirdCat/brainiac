#!/bin/sh
# Copyright (c) 2026 Nikolai Papin
#
# This file is part of Brainiac gamification and education platform
#
# This program is free software: you can redistribute it and/or modify
# it under the terms of the GNU Affero General Public License as published by
# the Free Software Foundation, either version 3 of the License, or
# (at your option) any later version.
#
# This program is distributed in the hope that it will be useful,
# but WITHOUT ANY WARRANTY; without even the implied warranty of
# MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
# GNU Affero General Public License for more details.
#
# You should have received a copy of the GNU Affero General Public License
# along with this program.  If not, see <https://www.gnu.org/licenses/>.

set -eu

migrations_dir="${MIGRATIONS_DIR:-/migrations}"

psql -v ON_ERROR_STOP=1 <<'SQL'
CREATE TABLE IF NOT EXISTS schema_migrations (
    filename TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
SQL

for file in "$migrations_dir"/*.sql; do
    [ -e "$file" ] || continue

    name=$(basename "$file")
    applied=$(psql -tAc "SELECT 1 FROM schema_migrations WHERE filename = '$name'")
    if [ "$applied" = "1" ]; then
        continue
    fi

    echo "Applying $name"
    {
        awk '
            $0 == "-- +goose Up" { up = 1; next }
            $0 == "-- +goose Down" { up = 0; next }
            up { print }
        ' "$file"
        printf "INSERT INTO schema_migrations (filename) VALUES ('%s');\n" "$name"
    } | psql -v ON_ERROR_STOP=1 --single-transaction
done
