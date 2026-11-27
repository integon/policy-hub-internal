# Policy Hub

A small, read-only HTTP service exposing WSO2-compatible policy metadata and definitions.

## Run locally

```bash
go run ./cmd/policy-hub
```

By default the service listens on `:8080` and reads policies from `./policies`.

```bash
POLICY_HUB_ADDR=:8080 \
POLICY_HUB_DATA_DIR=./policies \
POLICY_HUB_ALLOWED_ORIGINS=https://publisher.example.com \
go run ./cmd/policy-hub
```

## Policy directory layout

Each policy version is a directory containing `metadata.json` and `policy-definition.yaml`:

```text
policies/
└── example-policy/
    └── 1.0/
        ├── metadata.json
        └── policy-definition.yaml
```

Example metadata:

```json
{
  "name": "example-policy",
  "displayName": "Example Policy",
  "version": "1.0",
  "provider": "Integon",
  "categories": ["Security"],
  "description": "An example custom policy."
}
```

`isLatest` is calculated by the service per policy name; it is not required in the metadata file. Versions are compared as dot-separated numeric components (for example, `1.10` is newer than `1.9`).

## API

- `GET /healthz`
- `GET /policies?offset=0&limit=100`
- `GET /policies/{name}/versions/{version}`
- `GET /policies/{name}/versions/{version}/definition`

The list response includes `count`, `pagination`, `data`, and a request-specific `meta` object. `count` and `pagination.total` represent the total number of policy versions before pagination.

## Kubernetes / ConfigMaps

Mount ConfigMap keys into the directory layout above. See `deploy/kubernetes/` for an example ConfigMap and Deployment using a projected volume.

ConfigMap volume updates are eventually reflected by Kubernetes in the mounted volume. The service reads the filesystem for each request, so it does not need a restart to discover updated files. Avoid `subPath` mounts, because those do not receive projected ConfigMap updates.

## TLS

TLS is optional for local development. In production, terminate TLS at an ingress / gateway or configure the service directly:

```bash
POLICY_HUB_TLS_CERT_FILE=/certs/tls.crt
POLICY_HUB_TLS_KEY_FILE=/certs/tls.key
```

The browser accessing Publisher must trust the certificate. Configure `POLICY_HUB_ALLOWED_ORIGINS` with the exact Publisher origin(s), comma-separated. An empty value allows no cross-origin browser requests.


## Import policies from the upstream Policy Hub

The importer fetches the paginated policy list, then retrieves the detail response and raw policy definition for every listed policy/version. It writes one ConfigMap per policy version, plus a projected-volume patch for the Policy Hub Deployment.

```bash
go run ./cmd/policy-importer \
  -endpoint "https://db720294-98fd-40f4-85a1-cc6a3b65bc9a-prod.e1-us-east-azure.choreoapis.dev/api-platform/policy-hub-api/policy-hub-public/v1.0" \
  -out deploy/kubernetes/policies-imported \
  -namespace policy-hub
```

If the source endpoint requires a bearer token, set `POLICY_HUB_SOURCE_TOKEN`. The endpoint can also be supplied through `POLICY_HUB_SOURCE_ENDPOINT`.

The importer writes:

- `deploy/kubernetes/policies-imported/policy-*.yaml`: one ConfigMap per policy version, containing the complete detail metadata as `metadata.json` and the upstream definition as `policy-definition.yaml`.
- `deploy/kubernetes/policies-imported/kustomization.yaml`: Kustomize resources for the generated ConfigMaps.
- `deploy/kubernetes/policies-imported/deployment-policies-patch.yaml`: projected-volume patch mounting all policies under `/etc/policy-hub/<policy-name>/<version>/`.

After importing, review the generated files and apply the complete deployment from the Kubernetes directory:

```bash
kubectl apply -k deploy/kubernetes
```

The root Kustomization applies the ConfigMaps and patches the Deployment to project all ConfigMaps into the expected directory layout. Run the importer again when you want to refresh the imported policy set. ConfigMaps no longer referenced by the generated Kustomization are not applied, but old objects already in the cluster are not automatically deleted.

The upstream policy list currently returns the latest listed version for each policy. The importer imports every version returned by the list endpoint; it does not enumerate historical versions that the list endpoint does not expose.
