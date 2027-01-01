#!/usr/bin/env bash
# Keep the entire fixture off the Internet. Containers have no published ports.
set -euo pipefail

image=${1:?pass an image name}
name="jobs-test-$RANDOM-$$"
db_image=postgres:17-alpine
cleanup() {
  docker rm -fv "$name" "$name-db" >/dev/null 2>&1 || true
  docker volume rm "$name-input" >/dev/null 2>&1 || true
  docker network rm "$name" >/dev/null 2>&1 || true
}
docker network create --internal "$name" >/dev/null
trap cleanup EXIT
password=$(openssl rand -hex 24)
docker run -d --name "$name-db" --network "$name" --tmpfs /var/lib/postgresql/data \
  -e POSTGRES_USER=jobs -e "POSTGRES_PASSWORD=$password" "$db_image" >/dev/null
for i in {1..45}; do
  if docker exec "$name-db" pg_isready -h 127.0.0.1 -U jobs >/dev/null; then break; fi
  sleep 1
done
sql() {
  docker exec "$name-db" psql -U jobs -d jobs -Atq -v ON_ERROR_STOP=1 -c "$1"
}

# A synthetic read-only catalog, including a board present in two files.
docker volume create "$name-input" >/dev/null
docker run --rm --network none -v "$name-input:/input" --entrypoint sh "$db_image" -ec '
  printf "greenhouse\tstudio-sample\tStudio\n" >/input/directory.tsv
  printf "greenhouse\tstudio-sample\n" >/input/priority.tsv
  printf "studio.example.org\tStudio\ttech\t\tgreenhouse:studio-sample\t-\n" >/input/portfolios.tsv
  printf "title\tInterior Designer\n" >/input/topics.tsv
  printf "7777777777777777771\n7777777777777777771\n" >/input/cider.txt
'
fixture_key=$(openssl rand -hex 24)
start() {
  docker run -d --name "$name" --network "$name" --network-alias jobs-mcp --read-only --pids-limit=64 \
    --memory=256m --cap-drop=ALL --security-opt=no-new-privileges:true \
    -e JOBS_MCP_HOST=jobs-mcp:8000 -e "JOBS_MCP_API_KEY=$fixture_key" \
    -e "DATABASE_URL=postgres://jobs:$password@$name-db/jobs?sslmode=disable" \
    --health-interval=2s --health-start-period=15s "$@" "$image" >/dev/null
}
ready() {
  for i in {1..45}; do
    state=$(docker inspect -f '{{.State.Health.Status}}' "$name")
    if [[ "$state" == healthy || "$state" == unhealthy ]]; then break; fi
    sleep 1
  done
  if [[ "$state" != healthy ]]; then docker logs "$name"; exit 1; fi
  docker exec "$name" /app/jobs health
  response=$(docker exec "$name-db" wget -T 10 -qO- \
    --header "Authorization: Bearer $fixture_key" --header 'Content-Type: application/json' \
    --header 'MCP-Protocol-Version: 2025-11-25' --header 'Accept: application/json, text/event-stream' \
    --post-data '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"status","arguments":{}}}' \
    http://jobs-mcp:8000/mcp)
  [[ $response == *'"structuredContent":'* && $response == *'"automaticSubmission":false'* ]]
  [[ $response == *'"sync":'"$1"* && $response == *'"ai":false'* && $response == *'"discovery":false'* ]]
}
empty() {
  sql "SELECT count(*) FROM (
      SELECT 1 FROM profiles UNION ALL SELECT 1 FROM searches UNION ALL SELECT 1 FROM documents
      UNION ALL SELECT 1 FROM applications UNION ALL SELECT 1 FROM career_editions
      UNION ALL SELECT 1 FROM training_progress UNION ALL SELECT 1 FROM training_attempts
      UNION ALL SELECT 1 FROM postings UNION ALL SELECT 1 FROM portfolio_companies
      UNION ALL SELECT 1 FROM portfolio_feeds UNION ALL SELECT 1 FROM crawl_boards
    ) AS saved;
    SELECT field FROM eures_topics;
    SELECT directory_version = '' FROM crawl_control;" | diff -u <(printf '0\nlatest\nt\n') -
}

echo 'Checking a fresh installation'
start
ready false
empty
for notice in ui-notices server-notices; do
  docker exec "$name-db" wget -T 10 -qO- --header "Host: 127.0.0.1:8000" "http://$name:8000/$notice.txt" |
    grep -i 'Copyright' >/dev/null
done
docker rm -fv "$name" >/dev/null
echo 'Checking explicit crawling without sources'
start -e JOBS_CRAWL=true
ready true
empty
docker rm -fv "$name" >/dev/null

echo 'Checking optional catalog import and restart'
mounted=(-v "$name-input:/catalog:ro" -e JOBS_CATALOG_DIR=/catalog -e JOBS_CRAWL=true)
# The explicit import must be repeatable without launching workers.
for i in 1 2; do
  docker run --rm --network "$name" --read-only --memory=256m --cap-drop=ALL \
    -v "$name-input:/catalog:ro" -e JOBS_CATALOG_DIR=/catalog \
    -e "DATABASE_URL=postgres://jobs:$password@$name-db/jobs?sslmode=disable" "$image" catalog-import
done
sql "SELECT count(*) FROM posting_hints; SELECT count(*) FROM crawl_boards WHERE checked IS NOT NULL;" |
  diff -u <(printf '1\n0\n') -
start "${mounted[@]}"
ready true
sql "SELECT source FROM crawl_boards ORDER BY source;
     SELECT company FROM portfolio_companies;
     SELECT field,term FROM eures_topics ORDER BY field;
     SELECT directory_version <> '' FROM crawl_control;" |
  diff -u <(printf 'eures:portal\ngreenhouse:studio-sample\nstudio.example.org\nlatest|\ntitle|Interior Designer\nt\n') -
docker rm -fv "$name" >/dev/null
sql "DELETE FROM eures_topics WHERE field='title';"
docker run --rm --network none -v "$name-input:/input" --entrypoint sh "$db_image" -ec \
  'rm /input/cider.txt && printf "Product design\n" >/input/discovery.txt'
start "${mounted[@]}"
ready true
sql "SELECT count(*) FROM crawl_boards;
     SELECT count(*) FROM portfolio_companies;
     SELECT field FROM eures_topics;" | diff -u <(printf '2\n1\nlatest\n') -
sql "SELECT count(*) FROM posting_hints;" | diff -u <(printf '1\n') -
echo 'Container checks passed'
