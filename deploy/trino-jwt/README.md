# Trino JWT key material

The Trino JWT private key is production secret material. Do not commit it to
the repository or put it in the frontend image.

Create the Kubernetes Secret in the `lakehouse` namespace from a private RSA
key:

```bash
kubectl -n lakehouse create secret generic lakehouse-trino-jwt \
  --from-file=private.pem=trino-jwt-private.pem \
  --dry-run=client -o yaml | kubectl apply -f -
```

The backend mounts it at `/etc/lakehouse/trino-jwt/private.pem` and signs
short-lived RS256 tokens for Trino. The local installer creates this Secret
once for local/demo profiles when it is missing; production deployments must
provide it before starting the backend. Trino should read the derived public key
from the cluster-internal backend Service:

```text
http://lakehouse-platform-api.lakehouse.svc.cluster.local:8080/api/v1/auth/trino-jwks.json
```

The public frontend route `/.well-known/trino-jwks.json` is disabled and
returns `404`; only the derived public key is served to the internal Trino
Coordinator.

Generate a new key with:

```bash
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 \
  -out trino-jwt-private.pem
chmod 600 trino-jwt-private.pem
```
