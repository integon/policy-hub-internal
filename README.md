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

## Import policies from the upstream Policy Hub

The importer fetches the paginated policy list, then retrieves the detail response and raw policy definition for every listed policy/version. It writes one ConfigMap per policy version, plus a projected-volume patch for the Policy Hub Deployment.

```bash
go run ./cmd/policy-importer \
  -endpoint "https://db720294-98fd-40f4-85a1-cc6a3b65bc9a-prod.e1-us-east-azure.choreoapis.dev/api-platform/policy-hub-api/policy-hub-public/v1.0" \
  -out ./policies
```

## Image

The repository contains a simple Dockerfile to build the image:
```bash
docker build -t <image-name:tag> .
```

## Kubernetes

The repository contains simple k8s resource-yaml-files to deploy the policy hub with. These are stored in ./deploy/kubernetes. Make sure you build and push the image first and then reference it in the deployment.yaml.

## Policies update & deployment

The downloaded policies (default in ./policies) must be compressed (tar) and applied as a configMap in the namespace where the policy hub is deployed. To create a tar and a configMap use the follwing command:
```bash
(cd policies && tar -cf ../policies.tar *)
cat <<EOF > deploy/kubernetes/cm-policies.yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: policy-hub-policies
binaryData:
  policies.tar: $(base64 -w 0 policies.tar)
EOF
```

## Additional / Custom Policies

Additional policies can be added to the policies folder and also included in the policies.tar file. The easiest way is to create the needed folders and files directly in the policies folder and run the command to create the configmap from it