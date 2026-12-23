#!/usr/bin/env bash
# Requires the Java 1.6.0 comparison jar, Node 24+ and Docker.
set -Eeuo pipefail
cd "$(dirname "$0")/.."
export TMPDIR="$PWD/.scratch/temp" GOTMPDIR="$PWD/.scratch/temp"
mkdir -p "$TMPDIR"
work=$(mktemp -d "$TMPDIR/transfer.XXXXXXXX")
containers=()
pid=
worker=
cleanup() {
    if [[ -n $worker ]]; then kill "$worker" 2>/dev/null || true; fi
    if [[ -n $pid ]]; then
        kill "$pid" 2>/dev/null || true
        wait "$pid" || true
    fi
    if (( ${#containers[@]} )); then docker rm -f "${containers[@]}" >/dev/null; fi
    rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 1' INT TERM

trap 'echo "迁移演练失败，脚本第 $LINENO 行" >&2' ERR
unset BOOKMARK_ICON_ALLOW_PRIVATE GITHUB_CLIENT_ID GITHUB_SECRET PROXY_IP PROXY_PORT SMTP_HOST SMTP_PORT SMTP_USERNAME SMTP_PASSWORD
export INITIAL_ADMIN_PASSWORD=Admin_123 JWT_SECRET=isolated-transfer BOOKMARK_HOST=http://127.0.0.1
export BOOKMARK_LISTEN=127.0.0.1:0 BOOKMARK_BING_HOST="" BOOKMARK_FILE_SAVE_PATH="$work/uploads"
mkdir -p "$work/bookmark_front/public/static" "$work/uploads/files/public"
cp -r cmd internal go.mod go.sum release.go "$work/"
sed -E 's/("appVersion" *: *")[^"]+"/\12.0.0"/' bookmark_front/public/static/version.json > "$work/bookmark_front/public/static/version.json"
(cd "$work" && go build -o bookmark ./cmd/bookmark)
sed -i 's/"2.0.0"/"2.0.1"/' "$work/bookmark_front/public/static/version.json"
(cd "$work" && go build -o wrong-version ./cmd/bookmark)

mysql=$(docker run --rm -d --tmpfs /var/lib/mysql -p 127.0.0.1::3306 \
    -e MYSQL_DATABASE=bookmark -e MYSQL_ROOT_PASSWORD=test-root -e MYSQL_ROOT_HOST=% \
    mysql:8.0 --lower-case-table-names=1)
containers+=("$mysql")
redis=$(docker run --rm -d -p 127.0.0.1::6379 redis:7-alpine)
containers+=("$redis")
for ((i=0; i<150; i++)); do
    if docker exec -e MYSQL_PWD=test-root "$mysql" mysql -h127.0.0.1 -uroot -e 'SELECT 1' >/dev/null 2>&1; then break; fi
    sleep 0.2
done
jar=("$(bash scripts/java-baseline.sh)"/bookMarkService/web/target/bookmark-web-*.jar)
(cd "$work" && exec java -Djava.io.tmpdir="$work" -jar "${jar[0]}" \
    --server.address=127.0.0.1 --server.port=0 --fileSavePath="$work/uploads/" \
    --spring.datasource.url="jdbc:mysql://$(docker port "$mysql" 3306/tcp)/bookmark?sslMode=DISABLED&allowPublicKeyRetrieval=true&serverTimezone=UTC" \
    --spring.datasource.username=root --spring.datasource.password=test-root \
    --spring.data.redis.host=127.0.0.1 --spring.data.redis.port="$(docker port "$redis" 6379/tcp | cut -d: -f2)" \
    --urlIconAddress=http://127.0.0.1:0 --bing.host=http://127.0.0.1:0) > "$work/server.log" 2>&1 &
pid=$!
wait_site() {
    for ((i=0; i<400; i++)); do
        origin=$(sed -nE 's/.*已监听 //p;s/.*Tomcat started on port ([0-9]+).*/http:\/\/127.0.0.1:\1/p' "$work/server.log" | tail -1)
        [[ -n $origin ]] && break
        kill -0 "$pid" || exit 1
        sleep 0.1
    done
    [[ $origin =~ ^http://127\.0\.0\.1:[0-9]+$ ]]
}

stop_site() {
    kill "$pid"
    wait "$pid" || true
    pid=
}
wait_site
node scripts/verify-sync-pairing.mjs "$origin" --java "$work/replay.json"
api() {
    curl -fsS -H 'Content-Type: application/json' "$origin/bookmark/api/$@"
}
admin_login() {
    api user/login -d '{"str":"admin","password":"123456"}' |
        node -pe 'JSON.parse(require("fs").readFileSync(0)).data || ""'
}
old=$(admin_login)
[[ -n $old ]]
old_plugin=$(api user/pluginSession -X POST -H "jwt-token: $old" |
    node -pe 'JSON.parse(require("fs").readFileSync(0)).data || ""')
[[ -n $old_plugin && $old_plugin != "$old" ]]
api "user/authCode?email=admin@example.com" | grep -q '"code":1'
[[ $(docker exec "$redis" redis-cli GET admin@example.com_authCode) == 123456 ]]
# Seed an unconsumed V33 verification link without sending mail.
link=0123456789abcdef0123456789abcdef
docker exec "$redis" redis-cli SET "update_email_$link" \
    '{"userId":1,"currentEmail":"admin@example.com","newEmail":"pending@test.invalid"}' EX 900 | grep -q OK
stop_site
cp bookmark_front/public/static/img/bookmarkLogo.png "$work/uploads/files/public/avatar.png"
cp bookmark_front/public/favicon.ico "$work/uploads/files/public/favicon.ico"
printf private > "$work/uploads/files/private.txt"

sql() {
    docker exec -i -e MYSQL_PWD=test-root "$mysql" mysql -uroot --default-character-set=utf8mb4 -BN bookmark "$@"
}
snapshot() {
    docker exec -e MYSQL_PWD=test-root "$mysql" mysqldump -uroot --skip-comments --skip-lock-tables bookmark
}
sql <<'SQL'
CREATE USER 'source_reader'@'%' IDENTIFIED BY 'source-secret';
GRANT SELECT ON bookmark.* TO 'source_reader'@'%';
UPDATE user SET icon='/files/public/avatar.png',newEmail='pending@test.invalid',lastSyncAnnounceDate=42 WHERE userId=1;
UPDATE user SET status=0,isAdmin=1 WHERE userId=3;
INSERT INTO user(userId,username,email,icon,password,githubId) VALUES
 (10,'oauth','oauth@test.invalid','','',12345),(80,'deleted','deleted@test.invalid','','',999);
DELETE FROM user WHERE userId=80;
UPDATE search_engine SET name='个人检索',url='https://search.invalid/?q=%s',icon='custom' WHERE userId=1 AND checked=1;
INSERT INTO global_config VALUES ('custom','fixture-secret','保留'),('appVersion','1.6.0','旧版本');
INSERT INTO feedback VALUES (41,1,'bug','feedback-secret'),(42,NULL,'advice','匿名');
INSERT INTO notify_announce VALUES(44,1,'公告',NULL,30,31,32);
INSERT INTO user_notify_announce VALUES (1,44,1,35),(3,44,0,NULL);
INSERT INTO bookmark(bookmarkId,userId,path,type,name,url,icon,sort,addTime,createTime,visitNum,searchKey) VALUES
 (101,1,'.90',1,'恢复子树','','',8,33,44,0,'wrong'),
 (102,1,'.90.101',0,'书签','https://example.invalid/','/files/public/favicon.ico',3,66,77,88,'wrong'),
 (103,1,'.91',0,'同账号','','',6,11,22,0,''),
 (104,3,'.92',0,'禁用账号','','',7,22,44,0,''),
 (105,1,'',1,'迁移恢复','','',8,33,44,0,''),
 (600,1,'',1,'已删','','',8,33,44,0,'');
DELETE FROM bookmark WHERE bookmarkId=600;
INSERT INTO pin_bookmark VALUES (29,1,102,1,NULL);
INSERT INTO bookmark_sync_pair(pairId,userId,profileUuid,chromeRootId,appRootBookmarkId,createTime,updateTime)
 VALUES ('00000000-0000-4000-8000-000000000001',1,UUID(),'root',101,1,2);
INSERT INTO bookmark_sync_item(pairId,appBookmarkId,chromeId,createTime) VALUES
 ('00000000-0000-4000-8000-000000000001',102,'descendant',1),
 ('00000000-0000-4000-8000-000000000001',103,'moved',1);
SQL
args=(migrate transfer --mysql-host 127.0.0.1 --mysql-port "$(docker port "$mysql" 3306/tcp | cut -d: -f2)" --mysql-database bookmark --mysql-user source_reader)
export BOOKMARK_MYSQL_PASSWORD=source-secret
pg_sql() {
    docker exec "$pg" psql -X -v ON_ERROR_STOP=1 -U target_user -d "$db" -Atq -c "$1"
}
new_db() {
    pg_sql "CREATE DATABASE $1"
    db=$1
    export BOOKMARK_DATABASE_URL="postgres://target_user:target-secret@$endpoint/$db?sslmode=disable"
}
check() {
    local status=0
    timeout 20 "$work/${bin:-bookmark}" "${args[@]}" > "$work/result" 2>&1 || status=$?
    if grep -Eq 'source_reader|secret|target_user|已监听|@test.invalid|[a-f0-9]{40}' "$work/result" ||
        [[ $status != "$1" ]] || ! grep -q "$2" "$work/result"; then
        echo "迁移退出码 $status，预期 $1 和 $2" >&2
        exit 1
    fi
}
reject_start() {
    local status=0
    timeout 5 "$work/bookmark" > "$work/server.log" 2>&1 || status=$?
    [[ $status == 1 ]] && grep -q "$1" "$work/server.log"
}
invalid() {
    new_db "$1"
    sql -e "$2"
    check 1 "$3"
    [[ $(pg_sql "SELECT status FROM site_state") == importing ]]
    [[ $(pg_sql "SELECT to_regclass('users') IS NULL") == t ]]
    reject_start '未完成'
    check 1 '非空'
    sql -e "$4"
}
for image in 15-alpine 16-alpine 17-alpine 18; do
    volume=/var/lib/postgresql/data
    if [[ $image == 18 ]]; then volume=/var/lib/postgresql; fi
    pg=$(docker run --rm -d --tmpfs "$volume" -p 127.0.0.1::5432 -e POSTGRES_USER=target_user         -e POSTGRES_PASSWORD=target-secret "postgres:$image")
    containers+=("$pg")
    endpoint=$(docker port "$pg" 5432/tcp)
    for ((i=0; i<150; i++)); do
        if docker exec "$pg" pg_isready -h 127.0.0.1 -U target_user >/dev/null; then break; fi
        sleep 0.2
    done
    db=postgres
    new_db trial
    if [[ $image == 15-alpine ]]; then
        check 1 '需要 PostgreSQL 16'
        [[ $(pg_sql "SELECT to_regclass('site_state') IS NULL") == t ]]
        continue
    fi
    if [[ $image == 16-alpine ]]; then
        bin=wrong-version check 1 '网页版版本号'
        BOOKMARK_MYSQL_PASSWORD=wrong-secret check 1 '无法连接 MySQL'
        BOOKMARK_DATABASE_URL="${BOOKMARK_DATABASE_URL/target-secret/wrong-secret}" check 1 '无法连接 PostgreSQL'
        sql -e "UPDATE flyway_schema_history SET success=0 WHERE installed_rank=33"
        check 1 '失败记录'
        sql -e "UPDATE flyway_schema_history SET success=1;
            CREATE TABLE last_version AS SELECT * FROM flyway_schema_history WHERE installed_rank=33;
            DELETE FROM flyway_schema_history WHERE installed_rank=33"
        check 1 '当前版本为 V32'
        sql -e "INSERT INTO flyway_schema_history SELECT * FROM last_version; DROP TABLE last_version;
            INSERT INTO flyway_schema_history(installed_rank,version,description,type,script,installed_by,execution_time,success)
            VALUES (34,'34','next','SQL','next','test',1,1)"
        check 1 '超出 V33'
        sql -e "DELETE FROM flyway_schema_history WHERE installed_rank=34"
        [[ $(pg_sql "SELECT to_regclass('site_state') IS NULL") == t ]]
        pg_sql "CREATE TABLE saved AS SELECT 42 AS id"
        check 1 '非空'
        [[ $(pg_sql "SELECT id FROM saved") == 42 ]]
        invalid disabled "UPDATE user SET status=0 WHERE userId=1" '启用的管理员' "UPDATE user SET status=1 WHERE userId=1"
        invalid badstatus "UPDATE user SET status=2 WHERE userId=3" '字段' "UPDATE user SET status=0 WHERE userId=3"
        invalid badadmin "UPDATE user SET isAdmin=2 WHERE userId=3" '字段' "UPDATE user SET isAdmin=1 WHERE userId=3"
        invalid loginid "UPDATE user SET username='admin@example.com' WHERE userId=10" '身份冲突' "UPDATE user SET username='oauth' WHERE userId=10"
        invalid badpass "UPDATE user SET password='bad' WHERE userId=10" '凭据' "UPDATE user SET password='' WHERE userId=10"
        invalid ambiguous "UPDATE user SET githubId=12345 WHERE userId=1" '身份' "UPDATE user SET githubId=-1 WHERE userId=1"
        invalid crossed "UPDATE bookmark SET path='.101' WHERE bookmarkId=104" '归属' "UPDATE bookmark SET path='.92' WHERE bookmarkId=104"
        invalid mapping "UPDATE bookmark_sync_item SET appBookmarkId=104 WHERE chromeId='moved'" '归属' "UPDATE bookmark_sync_item SET appBookmarkId=103 WHERE chromeId='moved'"
        invalid badreceipt "UPDATE bookmark_sync_pair SET lastOperationId=UUID() WHERE chromeRootId='root'" '回执' "UPDATE bookmark_sync_pair SET lastOperationId=NULL WHERE chromeRootId='root'"

        # Stall the actual bookmark COPY after accounts and feedback have
        # been written. Do not lock site_state here, V3 is altering it.
        new_db interrupted
        pg_sql "CREATE FUNCTION stall() RETURNS trigger LANGUAGE plpgsql AS \$\$
            BEGIN PERFORM pg_sleep(60); RETURN NEW; END \$\$;
            CREATE FUNCTION install_stall() RETURNS event_trigger LANGUAGE plpgsql AS \$\$
            BEGIN
                IF EXISTS (SELECT FROM pg_event_trigger_ddl_commands() WHERE object_identity='public.bookmark') THEN
                    CREATE TRIGGER stall BEFORE INSERT ON bookmark FOR EACH ROW EXECUTE FUNCTION stall();
                END IF;
            END \$\$;
            CREATE EVENT TRIGGER stall ON ddl_command_end WHEN TAG IN ('CREATE TABLE') EXECUTE FUNCTION install_stall()"
        "$work/bookmark" "${args[@]}" > "$work/interrupt.log" 2>&1 &
        worker=$!
        for ((i=0; i<80; i++)); do
            [[ $(pg_sql "SELECT count(*) FROM pg_stat_activity WHERE wait_event='PgSleep'") == 1 ]] && break
            sleep 0.1
        done
        [[ $(pg_sql "SELECT to_regclass('site_state') IS NOT NULL AND to_regclass('users') IS NULL AND to_regclass('feedback') IS NULL") == t ]]
        [[ $(pg_sql "SELECT count(*) FROM pg_stat_activity WHERE wait_event='PgSleep' AND query ILIKE 'copy %bookmark%'") == 1 ]]
        reject_start '正在初始化或迁移'
        check 1 '正在初始化或迁移'
        kill -KILL "$worker"
        wait "$worker" 2>/dev/null || true
        worker=
        pg_sql "SELECT pg_terminate_backend(pid,5000) FROM pg_stat_activity WHERE datname=current_database() AND wait_event='PgSleep'" >/dev/null
        [[ $(pg_sql "SELECT status='importing' AND to_regclass('users') IS NULL FROM site_state") == t ]]
        reject_start '未完成'
        check 1 '非空'
    fi
    # Simulate a restore that reset AUTO_INCREMENT below a stale V33
    # reference. The skipped Pin must still reserve the historical ID.
    first=601
    if [[ $image == 18 ]]; then
        sql -e "INSERT INTO pin_bookmark VALUES (60,1,800,2,0)"
        first=801
    fi
    # Exercise a separate fresh installation with the same isolated 2.0.0 build.
    new_db fresh
    export BOOKMARK_FILE_SAVE_PATH="$work/fresh-$image"
    for password in 123456 Changed_123; do
        env -u BOOKMARK_MYSQL_PASSWORD INITIAL_ADMIN_PASSWORD="$password" "$work/bookmark" > "$work/server.log" 2>&1 &
        pid=$!
        wait_site
        [[ -n $(admin_login) ]]
        [[ $(pg_sql "SELECT count(*) FROM users WHERE is_admin AND username='admin'") == 1 ]]
        stop_site
    done
    export BOOKMARK_FILE_SAVE_PATH="$work/copy-$image"
    cp -a "$work/uploads" "$BOOKMARK_FILE_SAVE_PATH"
    snapshot > "$work/source.sql"
    new_db migrated
    check 0 '迁移完成'
    grep -q '恢复条目=4 新增目录=2' "$work/result"
    grep -Fxq "新增迁移恢复目录 账号=1 目录=$first" "$work/result"
    grep -Fxq "新增迁移恢复目录 账号=3 目录=$((first+1))" "$work/result"
    grep -Fxq "恢复条目 账号=1 ID=101 路径=.90 → .$first" "$work/result"
    grep -Fxq "恢复条目 账号=1 ID=102 路径=.90.101 → .$first.101" "$work/result"
    grep -Fxq "恢复条目 账号=1 ID=103 路径=.91 → .$first" "$work/result"
    grep -Fxq "恢复条目 账号=3 ID=104 路径=.92 → .$((first+1))" "$work/result"
    if [[ $image == 18 ]]; then
        grep -q 'pin_bookmark 源=4 导入=2 跳过=2' "$work/result"
    else
        grep -q 'pin_bookmark 源=3 导入=2 跳过=1' "$work/result"
    fi
    grep -q 'bookmark_sync_item .*跳过=5' "$work/result"
    check 1 '非空'
    snapshot | cmp -s "$work/source.sql" -
    [[ $(pg_sql "SELECT schema_version=9 AND accounts_initialized AND status='ready' FROM site_state") == t ]]
    [[ $(pg_sql "SELECT count(*) FROM users WHERE status=0 AND is_admin") == 1 ]]
    [[ $(pg_sql "SELECT new_email='' AND icon='/files/public/avatar.png' AND last_sync_announce_date=42 FROM users WHERE user_id=1") == t ]]
    [[ $(pg_sql "SELECT github_id FROM users WHERE password=''") == 12345 ]]
    [[ $(pg_sql "SELECT user_id=1 AND type='bug' AND content='feedback-secret' FROM feedback WHERE feedback_id=41") == t ]]
    [[ $(pg_sql "SELECT user_id IS NULL AND content='匿名' FROM feedback WHERE feedback_id=42") == t ]]
    [[ $(pg_sql "SELECT user_id=1 AND bookmark_id=102 AND sort=1 AND create_date=0 FROM pin_bookmark WHERE id=29") == t ]]
    [[ $(pg_sql "SELECT checked AND url='https://search.invalid/?q=%s' AND icon='custom' FROM search_engine WHERE user_id=1 AND name='个人检索'") == t ]]
    [[ $(pg_sql "SELECT read_date FROM user_notify_announce WHERE user_id=1 AND status=1") == 35 ]]
    [[ $(pg_sql "SELECT count(*) FROM search_engine WHERE checked") == 3 ]]
    [[ $(pg_sql "SELECT value FROM global_config WHERE code='custom'") == fixture-secret ]]
    [[ $(pg_sql "SELECT count(*) FROM bookmark_sync_item WHERE user_id=1") == 2 ]]
    [[ $(pg_sql "SELECT path='.$first.101' AND visit_num=88 AND sort=3 AND search_key LIKE '%shuqian%' AND icon='/files/public/favicon.ico' FROM bookmark WHERE bookmark_id=102") == t ]]
    [[ $(pg_sql "SELECT path FROM bookmark WHERE bookmark_id=104") == .$((first+1)) ]]
    [[ $(pg_sql "SELECT version FROM users WHERE user_id=1") == 1 ]]
    for run in first restart; do
        env -u BOOKMARK_MYSQL_PASSWORD INITIAL_ADMIN_PASSWORD= "$work/bookmark" > "$work/server.log" 2>&1 &
        pid=$!
        wait_site
        if [[ $run == first ]]; then
            node scripts/verify-sync-pairing.mjs "$origin" --restart "$work/replay.json"
        else
            node scripts/verify-sync-pairing.mjs "$origin" --restart "$work/replay.json" "$work/continued.json"
        fi
        for file in avatar.png favicon.ico; do
            curl -fsS "$origin/files/public/$file" | cmp - "$work/uploads/files/public/$file"
        done
        [[ $(curl -s -o /dev/null -w '%{http_code}' "$origin/files/private.txt") == 404 ]]
        disabled=$(pg_sql "SELECT username FROM users WHERE user_id=3")
        api user/login -d "{\"str\":\"$disabled\",\"password\":\"Sample_123\"}" | grep -q '已被禁用'
        api user/loginStatus -H "jwt-token: $old" | grep -q '"code":-1'
        api user/loginStatus -H "jwt-token: $old_plugin" | grep -q '"code":-1'
        api "baseInfo/verifyEmail?secret=$link" | grep -q '验证链接已失效'
        api user/resetPassword -d '{"email":"admin@example.com","password":"Reset_123","authCode":"123456"}' | grep -q '验证码错误'
        api common/config/global | grep -q '"appVersion":"2.0.0"'
        plugin=$(node -p "require('./bookmark_front/public/static/version.json').pluginVersion")
        api common/config/global | grep -Fq "\"pluginVersion\":\"$plugin\""
        token=$(admin_login)
        [[ -n $token ]]
        api bookmark/currentUser -H "jwt-token: $token" | node -e '
            const tree = JSON.parse(require("fs").readFileSync(0)).data;
            const link = tree["." + process.argv[1] + ".101"].find(x => x.bookmarkId === 102);
            if (!link.searchKey.includes("shuqian") || Object.values(tree).flat().some(x => x.bookmarkId === 104)) process.exit(1);
        ' "$first"
        api user/manage/admin -H "jwt-token: $token" -d '{"userId":1,"isAdmin":false}' | grep -q '至少需要保留'
        if [[ $run == first ]]; then
            api bookmark -X PUT -H "jwt-token: $token" -d '{"path":"","name":"after","type":1,"url":""}' | grep -q "\"bookmarkId\":$((first+2))"
            api user -X PUT -d '{"username":"NewUser","email":"new@test.invalid","password":"Sample_123"}' | grep -q '"code":1'
        fi
        [[ $(pg_sql "SELECT user_id FROM users WHERE username='NewUser'") == 81 ]]
        [[ $(pg_sql "SELECT count(*) FROM bookmark WHERE bookmark_id=$((first+2))") == 1 ]]
        stop_site
    done
    env -u BOOKMARK_MYSQL_PASSWORD INITIAL_ADMIN_PASSWORD= "$work/bookmark" > "$work/server.log" 2>&1 &
    pid=$!
    wait_site
    node scripts/verify-sync-pairing.mjs "$origin" --restart "$work/continued.json"
    stop_site
    snapshot | cmp -s "$work/source.sql" -
    [[ $(docker exec "$redis" redis-cli EXISTS "update_email_$link" admin@example.com_authCode) == 2 ]]
    echo "PostgreSQL $image 全新安装、迁移、重放和重启通过"
done
