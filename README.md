# K8s Home Lab Demo (Go)

A lightweight Go web application + REST API designed for experimenting with Kubernetes home labs. It automatically runs in **stateless (in-memory)** mode when `DATABASE_URL` is unset, or **PostgreSQL** mode when `DATABASE_URL` is provided.

## Features

- **Embedded Web UI** (`/`) showing Kubernetes pod metadata (`HOSTNAME`, `NODE_NAME`, `POD_IP`, `POD_NAMESPACE`), storage mode badge, uptime, request counter, and a notes/tasks list to test ephemeral vs. persistent state.
- **JSON API**:
  - `GET /api/info` — Pod & runtime metadata
  - `GET /api/items` — List items
  - `POST /api/items` — Create item (`{"title": "..."}`)
  - `PATCH /api/items/{id}/toggle` — Toggle done status
  - `DELETE /api/items/{id}` — Delete item
- **Kubernetes Probes**:
  - `GET /healthz` — Liveness probe
  - `GET /readyz` — Readiness probe (pings PostgreSQL when enabled)
- **Graceful Shutdown**: Handles `SIGINT` / `SIGTERM` cleanly for zero-downtime rolling updates.

---

## Run Locally

### Without Database (in-memory)

```bash
go run .
# Open http://localhost:8080
```

### With PostgreSQL

```bash
export DATABASE_URL="postgres://demo:demopassword@localhost:5432/k8sdemo?sslmode=disable"
go run .
```

The app automatically creates the `items` table on startup.

---

## Build Container Image

```bash
docker build -t k8s-demo:latest .
```

If using **k3s**, **kind**, or **microk8s** without a private registry, load the local image into your cluster:

```bash
# kind
kind load docker-image k8s-demo:latest

# k3s
docker save k8s-demo:latest | sudo k3s ctr images import -
```

---

## Deploy to Kubernetes

### Option 1: Without Database (Stateless / In-Memory)

```bash
kubectl apply -f k8s/stateless/app.yaml
```

Port-forward to test:

```bash
kubectl -n k8s-demo port-forward svc/k8s-demo 8080:80
```

Because there are 2 replicas and each uses its own in-memory store, refreshing `/api/info` or `/` shows load-balancing across pods and demonstrates why stateless pods don't share state.

### Option 2: With PostgreSQL (StatefulSet + PVC)

```bash
kubectl apply -f k8s/with-db/postgres.yaml
kubectl apply -f k8s/with-db/app.yaml
```

Port-forward to test:

```bash
kubectl -n k8s-demo port-forward svc/k8s-demo 8080:80
```

Both replicas share the same PostgreSQL database (`postgres.k8s-demo.svc.cluster.local:5432`), and data persists across pod restarts.

### Optional: Ingress

```bash
kubectl apply -f k8s/ingress.yaml
```

Add `<cluster-ip> k8s-demo.local` to `/etc/hosts` and visit `http://k8s-demo.local`.

### Cleanup

```bash
kubectl delete namespace k8s-demo
```

---

## Deploy with Helm

The chart in `charts/k8s-demo` deploys the app **with PostgreSQL enabled by default**.

### With PostgreSQL (default)

```bash
helm upgrade --install k8s-demo ./charts/k8s-demo \
  --namespace k8s-demo \
  --create-namespace
```

### Without Database (in-memory)

```bash
helm upgrade --install k8s-demo ./charts/k8s-demo \
  --namespace k8s-demo \
  --create-namespace \
  --set postgresql.enabled=false
```

### Uninstall

```bash
helm uninstall k8s-demo --namespace k8s-demo
```

---

## CI/CD (GitHub Container Registry)

The workflow in `.github/workflows/publish-image.yml` runs `go test -v ./...` and builds a multi-arch (`linux/amd64`, `linux/arm64`) image, publishing it to `ghcr.io/<owner>/<repo>` on pushes to `main` or `v*.*.*` tags using `GITHUB_TOKEN`.

To deploy the published GHCR image with Helm:

```bash
helm upgrade --install k8s-demo ./charts/k8s-demo \
  --namespace k8s-demo \
  --create-namespace \
  --set image.repository=ghcr.io/<owner>/<repo> \
  --set image.tag=latest
```
