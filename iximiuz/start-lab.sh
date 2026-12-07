#!/usr/bin/env bash
set -euo pipefail
cd /home/laborant/victoria-guide
for image in victoria-guide-gateway:local victoria-guide-controller:local victoriametrics/victoria-metrics:v1.157.0 victoriametrics/vmagent:v1.157.0; do
  if ! docker image inspect "${image}" >/dev/null 2>&1; then
    docker load -i /opt/victoria-guide/images.tar
    break
  fi
done
docker compose up -d --no-build
for attempt in $(seq 1 60); do
  if curl -fsS http://127.0.0.1:8080/health >/dev/null; then break; fi
  sleep 1
done
curl -fsS -X POST -H 'Content-Type: application/json' \
  -d '{"lesson":"orientation","mode":"demonstration","key":"clear river kite"}' \
  http://127.0.0.1:8080/lab/api/start >/dev/null
curl -fsS http://127.0.0.1:8080/ >/dev/null
echo "VictoriaMetrics Guide ready at port 8080"
