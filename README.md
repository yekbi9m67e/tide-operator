# tide-operator

A small Kubernetes controller that scales a workload to a declared replica
count only while a scheduled window is open, and back to a fallback count
outside it.

## Why

Staging and batch clusters follow business hours. Teams otherwise encode that
in cron jobs that patch `spec.replicas` blindly, with no ordering, no overlap
rules, and no visible state when two jobs disagree. A `ScaleSchedule` is a
reviewable object: windows are validated, overlaps resolve deterministically,
and status shows the count that is being enforced and the window responsible.

The controller does not replace HPA. Point HPA at the workload for load-based
scaling and use this controller for the timeline; if you run both, remove
`spec.replicas` from HPA ownership by using `minReplicas`/`maxReplicas`
windows instead of hard replica counts.

## Architecture

```
                ┌──────────────────────────────┐
                │  ScaleSchedule (CRD)         │
                │  windows / fallback / tz     │
                └──────────────┬───────────────┘
                               │ watch
                    ┌──────────▼───────────┐
                    │ controller           │
                    │ compile → resolve    │
                    └──────────┬───────────┘
                               │ spec.replicas
                ┌──────────────▼───────────────┐
                │ Deployment / StatefulSet     │
                └──────────────────────────────┘
```

A diagram placeholder for the rendered version lives in
[`docs/`](docs/) once the first release is cut.

Resolution rules, in order:

1. All windows are compiled; an unknown day, a bad clock, or a window whose
   end is not after its start is reported in the `Scheduled` condition.
2. Open windows are ranked by replica count, ties by name, so the result does
   not depend on list order.
3. With no open window the fallback count applies.

## CRD

```yaml
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: scaleschedules.platform.yekbi9m67e.github.io
spec:
  group: platform.yekbi9m67e.github.io
  scope: Namespaced
  names:
    kind: ScaleSchedule
    plural: scaleschedules
    singular: scaleschedule
    shortNames: [ssc]
  versions:
    - name: v1alpha1
      served: true
      storage: true
      subresources:
        status: {}
      schema:
        openAPIV3Schema:
          type: object
          properties:
            spec:
              type: object
              required: [targetRef, windows]
              properties:
                targetRef:
                  type: object
                  required: [apiVersion, kind, name]
                  properties:
                    apiVersion: {type: string}
                    kind: {type: string}
                    name: {type: string}
                timeZone:
                  type: string
                  default: UTC
                fallbackReplicas:
                  type: integer
                  minimum: 0
                  default: 1
                windows:
                  type: array
                  minItems: 1
                  items:
                    type: object
                    required: [name, days, start, end, replicas]
                    properties:
                      name: {type: string}
                      days:
                        type: array
                        minItems: 1
                        items: {type: string}
                      start: {type: string, pattern: '^([01][0-9]|2[0-3]):[0-5][0-9]$|^24:00$'}
                      end: {type: string, pattern: '^([01][0-9]|2[0-3]):[0-5][0-9]$|^24:00$'}
                      replicas: {type: integer, minimum: 0}
            status:
              type: object
              properties:
                desiredReplicas: {type: integer}
                activeWindow: {type: string}
                observedGeneration: {type: integer, format: int64}
```

## Install

Requires Go 1.22 and a cluster you can reach with the current kubeconfig.

```sh
kubectl apply -f config/crd/bases/platform.yekbi9m67e.github.io_scaleschedules.yaml
go run ./cmd/manager
```

The manager listens on `:8080` for metrics and `:8081` for `/healthz` and
`/readyz`. Pass `-leader-election` when running more than one replica.

## Usage

```yaml
apiVersion: platform.yekbi9m67e.github.io/v1alpha1
kind: ScaleSchedule
metadata:
  name: checkout-business-hours
  namespace: staging
spec:
  targetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: checkout
  timeZone: Europe/Prague
  fallbackReplicas: 1
  windows:
    - name: business-hours
      days: [weekdays]
      start: "08:00"
      end: "19:00"
      replicas: 4
    - name: release-freeze
      days: [mon, tue, wed]
      start: "09:00"
      end: "11:00"
      replicas: 6
```

```sh
kubectl -n staging get ssc checkout-business-hours -w
# NAME                    TARGET     REPLICAS   WINDOW           AGE
# checkout-business-hours checkout   6          release-freeze   4s
```

Both windows are open at 09:30 on Monday; `release-freeze` wins because 6 is
higher. At 11:00 the count drops to 4 until 19:00, then to the fallback.

## Layout

```
api/v1alpha1/          ScaleSchedule types and scheme registration
internal/scaling/      window compilation, resolution, next transition
internal/controller/   reconciler that applies the resolved count
cmd/manager/           manager entry point
```

## Development

```sh
go test ./...
go vet ./...
```

`internal/scaling` has no cluster dependency; `Reconciler.Clock` lets the
controller be driven at a fixed instant.

## Limitations

- Windows may not cross midnight yet; overnight on-call periods need two
  entries.
- Only workloads exposing `spec.replicas` are supported.
- Deleting a schedule mid-window leaves the target at the last applied count.

## License

MIT, see [LICENSE](LICENSE).
