#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

for tool in docker curl jq go; do
    if ! command -v "$tool" >/dev/null; then
        printf 'Для демонстрации нужна команда %s.\n' "$tool" >&2
        exit 1
    fi
done

task_url=http://localhost:8080
reminder_url=http://localhost:8081
response=$(mktemp)
trap 'rm -f "$response"' EXIT

request() {
    local expected=$1 method=$2 url=$3 status
    shift 3
    status=$(curl -sS --max-time 20 -o "$response" -w '%{http_code}' -X "$method" "$url" "$@")
    if [[ "$status" != "$expected" ]]; then
        printf '%s %s вернул HTTP %s, ожидался HTTP %s.\n' "$method" "$url" "$status" "$expected" >&2
        cat "$response" >&2
        return 1
    fi
    cat "$response"
}

create_task() {
    local body
    body=$(printf '%s' "$1" | jq -Rsc --arg deadline "$2" '{title: ., deadline: $deadline}')
    printf '%s' "$body" | request 201 POST "$task_url/tasks" -H 'Content-Type: application/json' --data-binary @-
}

docker compose up --build -d --wait --wait-timeout 180
curl --fail --silent --show-error --max-time 10 http://localhost:8082/ > "$response"
grep -q '<title>Swagger UI</title>' "$response"
curl --fail --silent --show-error --max-time 10 http://localhost:8082/openapi.yaml > "$response"
grep -q '^openapi:' "$response"
printf '\nSwagger UI и OpenAPI доступны на порту 8082.\n'

materials=$(create_task 'Купить материалы для ремонта' '2035-01-15T15:00:00Z' | jq -er '.id')
repair=$(create_task 'Сделать ремонт' '2035-01-15T15:00:00Z' | jq -er '.id')
printf '\nМатериалы — задача %s. Ремонт — задача %s.\n' "$materials" "$repair"
request 200 GET "$task_url/tasks" | jq -e --argjson materials "$materials" --argjson repair "$repair" \
    'any(.[]; .id == $materials) and any(.[]; .id == $repair)' >/dev/null
printf '%s' '{"title":"Сделать ремонт в комнате"}' | \
    request 200 PATCH "$task_url/tasks/$repair" -H 'Content-Type: application/json' --data-binary @- | \
    jq -e '.title == "Сделать ремонт в комнате"' >/dev/null
request 201 POST "$task_url/tasks/$repair/dependencies" -H 'Content-Type: application/json' \
    --data "$(jq -nc --argjson id "$materials" '{depends_on_id: $id}')"
request 200 GET "$task_url/tasks/$repair/dependencies" | jq -e --argjson id "$materials" \
    'length == 1 and .[0].depends_on_id == $id' >/dev/null
printf '\nОбратная зависимость образует цикл и возвращает HTTP 409.\n'
request 409 POST "$task_url/tasks/$materials/dependencies" -H 'Content-Type: application/json' \
    --data "$(jq -nc --argjson id "$repair" '{depends_on_id: $id}')" | jq -er '.error | select(contains("цикл"))'
request 200 GET "$task_url/tasks/$repair/can-start" | jq -e 'select(.allowed == false)'

printf '\nПервый старт ремонта возвращает HTTP 409.\n'
request 409 POST "$task_url/tasks/$repair/start" |
    jq -er '.error | select(. == "Нельзя начать задачу. Предыдущая задача не выполнена.")'
request 200 GET "$task_url/tasks/$repair" | jq -e 'select(.status == "created")'

printf '\nRedis после GET задачи.\n'
docker compose exec -T redis redis-cli GET "task:$repair" | \
    jq -e --argjson id "$repair" 'select(.id == $id and .status == "created")'
cache_ttl=$(docker compose exec -T redis redis-cli TTL "task:$repair")
if [[ "$cache_ttl" -le 0 ]]; then
    printf 'Кэш Redis не сохранил положительный TTL для задачи.\n' >&2
    exit 1
fi
printf 'TTL ключа Redis: %s с\n' "$cache_ttl"

request 200 POST "$task_url/tasks/$materials/start" | jq -e 'select(.status == "in_progress")'
request 200 POST "$task_url/tasks/$materials/complete" | jq -e 'select(.status == "completed")'
request 200 GET "$task_url/tasks/$repair/can-start" | jq -e 'select(.allowed == true)'
printf '\nПовторный старт ремонта возвращает HTTP 200.\n'
request 200 POST "$task_url/tasks/$repair/start" | jq -e 'select(.status == "in_progress")'
if [[ $(docker compose exec -T redis redis-cli EXISTS "task:$repair") != 0 ]]; then
    printf 'После старта в Redis остался старый ключ.\n' >&2
    exit 1
fi

late=$(create_task 'Просроченная задача для демонстрации' '2000-01-01T12:00:00Z' | jq -er '.id')
printf '\nОжидаем напоминание для задачи %s.\n' "$late"
reminder=''
for ((attempt=1; attempt<=30; attempt++)); do
    items=$(request 200 GET "$reminder_url/reminders")
    reminder=$(jq -c --argjson id "$late" '.[] | select(.task_id == $id)' <<< "$items")
    if [[ -n "$reminder" ]]; then
        jq -e --argjson id "$late" '[.[] | select(.task_id == $id)] | length == 1' <<< "$items" >/dev/null
        jq . <<< "$reminder"
        break
    fi
    sleep 2
done
if [[ -z "$reminder" ]]; then
    printf 'Напоминание не появилось за 60 секунд.\n' >&2
    docker compose logs --tail=20 task-service reminder-service >&2
    exit 1
fi

printf '\nДанные в PostgreSQL.\n'
docker compose exec -T postgres psql -U postgres -d tasks_db \
    -c "SELECT id, title, status FROM tasks WHERE id IN ($materials, $repair, $late) ORDER BY id;"
docker compose exec -T postgres psql -U postgres -d dependencies_db \
    -c "SELECT * FROM dependencies WHERE task_id = $repair;"
docker compose exec -T postgres psql -U postgres -d reminders_db \
    -c "SELECT task_id, message FROM reminders WHERE task_id = $late;"

printf '\nВызовы gRPC и получение события Kafka в Dependency Service.\n'
logs=$(docker compose logs --no-color dependency-service)
printf '%s\n' "$logs" | grep -E "CanStart\($repair\)"
printf '%s\n' "$logs" | grep -F "Kafka task.completed: задача $materials,"
docker compose ps

printf '\nUnit-тесты и покрытие.\n'
sh scripts/coverage.sh
