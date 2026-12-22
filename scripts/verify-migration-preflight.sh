#!/usr/bin/env bash
# Requires the Java comparison jar from scripts/java-baseline.sh.
set -euo pipefail
cd "$(dirname "$0")/.."
export TMPDIR="$PWD/.scratch/temp" GOTMPDIR="$PWD/.scratch/temp"
mkdir -p "$TMPDIR"
work=$(mktemp -d "$TMPDIR/preflight.XXXXXXXX")
source_id=
target_id=
cleanup() {
    if [[ -n $target_id ]]; then docker rm -f "$target_id" >/dev/null; fi
    if [[ -n $source_id ]]; then docker rm -f "$source_id" >/dev/null; fi
    rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 1' INT TERM

# Only change the embedded web version in disposable copies.
mkdir -p "$work/bookmark_front/public/static"
cp -r cmd internal go.mod go.sum release.go "$work/"
for version in 2.0.0 2.0.1; do
    sed -E 's/("appVersion" *: *")[^"]+"/\1'"$version"'"/' bookmark_front/public/static/version.json \
        > "$work/bookmark_front/public/static/version.json"
    (cd "$work" && go build -o "bookmark-$version" ./cmd/bookmark)
done
source_id=$(docker run --rm -d --tmpfs /var/lib/mysql -p 127.0.0.1::3306 \
    -e MYSQL_DATABASE=bookmark -e MYSQL_ROOT_PASSWORD=test-root -e MYSQL_ROOT_HOST=% \
    mysql:8.0 --lower-case-table-names=1)
port=$(docker port "$source_id" 3306/tcp | cut -d: -f2)
mysql_sql() {
    docker exec -i -e MYSQL_PWD=test-root "$source_id" mysql -h127.0.0.1 -uroot -BN bookmark "$@"
}
for ((attempt=0; attempt<150; attempt++)); do
    if mysql_sql -e 'SELECT 1' >/dev/null 2>&1; then break; fi
    sleep 0.2
done
mysql_sql -e "CREATE USER 'source_reader'@'%' IDENTIFIED BY 'source-secret'; GRANT SELECT ON bookmark.* TO 'source_reader'@'%'"
export JAVA_TOOL_OPTIONS="-Djava.io.tmpdir=$TMPDIR"
jarfile=("$(bash scripts/java-baseline.sh)"/bookMarkService/web/target/bookmark-web-*.jar)
(cd "$work" && jar xf "${jarfile[0]}" BOOT-INF/lib BOOT-INF/classes/db/migration)
cat > "$work/Fixture.java" <<'JAVA'
import org.flywaydb.core.Flyway;
class Fixture {
    public static void main(String[] args) {
        Flyway.configure().dataSource("jdbc:mysql://127.0.0.1:" + args[0] +
            "/bookmark?sslMode=DISABLED&allowPublicKeyRetrieval=true", "root", "test-root")
            .baselineOnMigrate(true).load().migrate();
    }
}
JAVA
migrate_fixture() {
    java -cp "$work/BOOT-INF/lib/*:$work/BOOT-INF/classes" "$work/Fixture.java" "$port" > "$work/flyway.log"
}
migrate_fixture

export BOOKMARK_MYSQL_PASSWORD=source-secret BOOKMARK_LISTEN=127.0.0.1:0
check() {
    local status=0
    timeout 12 "$work/bookmark-${version_to_test:-2.0.0}" migrate preflight \
        --mysql-host 127.0.0.1 --mysql-port "$port" --mysql-database bookmark --mysql-user source_reader \
        > "$work/result" 2>&1 || status=$?
    if grep -Eq 'source_reader|secret|target_user|已监听|迁移完成' "$work/result" ||
        [[ $status != "$1" ]] || ! grep -q "$2" "$work/result"; then
        echo "预检结果不符合预期 ($1, $2)，实际退出码 $status" >&2
        exit 1
    fi
}
pg_sql() {
    docker exec "$target_id" psql -X -v ON_ERROR_STOP=1 -U target_user -d bookmark -Atq -c "$1"
}
snapshot() {
    docker exec -e MYSQL_PWD=test-root "$source_id" mysqldump -uroot --skip-comments --skip-lock-tables bookmark
}
snapshot > "$work/before.sql"
for image in 15-alpine 16-alpine 17-alpine 18; do
    volume=/var/lib/postgresql/data
    if [[ $image == 18 ]]; then volume=/var/lib/postgresql; fi
    target_id=$(docker run --rm -d --tmpfs "$volume" -p 127.0.0.1::5432 -e POSTGRES_DB=bookmark \
        -e POSTGRES_USER=target_user -e POSTGRES_PASSWORD=target-secret "postgres:$image")
    endpoint=$(docker port "$target_id" 5432/tcp)
    export BOOKMARK_DATABASE_URL="postgres://target_user:target-secret@$endpoint/bookmark?sslmode=disable"
    for ((attempt=0; attempt<150; attempt++)); do
        if docker exec "$target_id" pg_isready -h 127.0.0.1 -U target_user -d bookmark >/dev/null; then break; fi
        sleep 0.2
    done
    if [[ $image == 15-alpine ]]; then
        check 1 '需要 PostgreSQL 16'
    else
        check 0 '预检通过.*未执行迁移'
        check 0 '预检通过.*未执行迁移'
    fi
    [[ $(pg_sql "SELECT count(*) FROM pg_class WHERE relnamespace='public'::regnamespace") == 0 ]]
    if [[ $image == 18 ]]; then
        snapshot | cmp -s "$work/before.sql" -
        # Existing sites can have a Flyway V1 baseline instead of a V1 SQL row.
        mysql_sql -e 'DROP DATABASE bookmark; CREATE DATABASE bookmark CHARACTER SET utf8mb4'
        mysql_sql < "$work/BOOT-INF/classes/db/migration/V1__init.sql"
        migrate_fixture
        check 0 '预检通过.*未执行迁移'
        version_to_test=2.0.1 check 1 '网页版版本号'
        BOOKMARK_MYSQL_PASSWORD=wrong-secret check 1 '无法连接 MySQL'
        BOOKMARK_DATABASE_URL="${BOOKMARK_DATABASE_URL/target-secret/wrong-secret}" check 1 '无法连接 PostgreSQL'
        pg_sql "CREATE SCHEMA other; CREATE TABLE other.saved(id int); INSERT INTO other.saved VALUES (7)"
        check 1 '目标库非空'
        [[ $(pg_sql 'SELECT id FROM other.saved') == 7 ]]
    fi
    docker rm -f "$target_id" >/dev/null
    target_id=
    echo "PostgreSQL $image OK"
done
check 1 '无法连接 PostgreSQL'
mysql_sql -e 'UPDATE flyway_schema_history SET success=0 WHERE installed_rank=12'
check 1 '失败记录'
mysql_sql -e "UPDATE flyway_schema_history SET success=1; INSERT INTO flyway_schema_history
    (installed_rank,version,description,type,script,installed_by,execution_time,success)
    VALUES (34,'34','later','SQL','later','test',1,1)"
check 1 '超出 V33'
mysql_sql -e 'DELETE FROM flyway_schema_history WHERE installed_rank>32'
check 1 '当前版本为 V32'
mysql_sql -e 'DELETE FROM flyway_schema_history WHERE installed_rank=15'
check 1 '版本缺失'
mysql_sql -e 'DROP TABLE flyway_schema_history'
check 1 '无法判定'
docker rm -f "$source_id" >/dev/null
source_id=
check 1 '无法连接 MySQL'
echo 'MySQL Flyway OK'
