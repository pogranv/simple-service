# simple-service

Сервис на Go принимает метрики нагрузки и считает скользящее среднее и z-score. Окно - 50 точек, аномалия - модуль z больше 2. Последний результат пишется в Redis.

JSON метрики: `timestamp`, `cpu`, `rps`. Сглаживается поле `rps`.

## Тесты

```bash
go test ./... -v
```

В выводе `TestAccuracy` есть MAPE, recall и доля ложных срабатываний.

## Локальный запуск

```bash
docker compose up --build
curl -s -X POST localhost:8080/metrics -d '{"timestamp":1,"cpu":15,"rps":50}'
curl -s localhost:8080/analyze
curl -s 'localhost:8080/analyze?cache=0'
curl -s localhost:8080/metrics
```

`cache=0` считает аналитику заново по окну. Без этого параметра ответ берется из Redis.

## Kubernetes

Кластер - локальный Minikube, runtime containerd. Образ из Docker Desktop сам туда не попадает.

```bash
docker build -t go-service:local .
minikube image load go-service:local
kubectl apply -f deploy/
```

В `deploy/` лежат Deployment, Service, ConfigMap, Redis, Ingress, HPA, ServiceMonitor и правило Prometheus `sum(anomaly_rate) > 5`. HPA: минимум 2 реплики, максимум 5, порог CPU 70%. У пода `requests.cpu` равен 10m.

С Mac адрес Minikube не открывается. Запросы к Ingress:

```bash
kubectl port-forward -n ingress-nginx svc/ingress-nginx-controller 8080:80
```
