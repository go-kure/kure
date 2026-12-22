# Garage Builders - Garage operator bucket and key kinds

[![Go Reference](https://pkg.go.dev/badge/github.com/go-kure/kure/pkg/kubernetes/garage.svg)](https://pkg.go.dev/github.com/go-kure/kure/pkg/kubernetes/garage)

The `garage` package provides the generated constructors for the bucket and key kinds of the [Garage operator](https://github.com/rajsinghtech/garage-operator) (`garage.rajsingh.info/v1beta1`). It is the canonical entry point for building an S3 bucket and its access key on a self-hosted Garage in kure. The Go types come from `github.com/rajsinghtech/garage-operator/api/v1beta1`, at the version kure's `go.mod` pins.

## Overview

Both kinds are namespaced and take `(name, namespace)`:

| Resource | Purpose |
|---|---|
| `GarageBucket` | A bucket on a `GarageCluster`: its alias, quotas, website hosting, lifecycle rules and the keys that may use it. |
| `GarageKey` | An access key on a `GarageCluster`, the `Secret` that holds its credentials, and the buckets it may use. |

**The other kinds of the group are not covered.** kure does not register the operator's cluster, node, admin token, replication and reference grant kinds, and generates no constructor for them.

Each block on this page is the body of an `Example` function in `example_test.go`, which `go test`
runs: it imports this package as `garage`, the upstream API as
`garagev1beta1 "github.com/rajsinghtech/garage-operator/api/v1beta1"`,
`k8s.io/apimachinery/pkg/api/resource`, `k8s.io/utils/ptr`, `github.com/go-kure/kure/pkg/kubernetes`,
and `fmt` for the line that prints what the example built.

## Constructors

Every kind this package registers has a generated `Create<Kind>` wrapper in `zz_generated_create.go`, produced from the scheme by `pkg/kubernetes/internal/gen` (`make gen-builders`, checked by `make check-builders` in CI). A wrapper delegates to `kubernetes.Create[T]` and emits **TypeMeta and identity only**: no default, no label, no spec value. The spec is the caller's own field assignment:

<!-- doc-example: pkg/kubernetes/garage ExampleCreateGarageBucket -->
```go
bucket := garage.CreateGarageBucket("app-data", "storage")
bucket.Spec.ClusterRef = garagev1beta1.ClusterReference{Name: "garage"}
bucket.Spec.DeletionPolicy = garagev1beta1.BucketDeletionPolicyRetain
bucket.Spec.Quotas = &garagev1beta1.BucketQuotas{MaxSize: ptr.To(resource.MustParse("10Gi"))}

kubernetes.AddLabel(bucket, "app", "shop")
fmt.Println(bucket.APIVersion, bucket.Kind, bucket.Namespace+"/"+bucket.Name, bucket.Spec.Quotas.MaxSize)
```
<!-- doc-example:end -->

A key names the buckets it may use, and the `Secret` the operator writes:

<!-- doc-example: pkg/kubernetes/garage ExampleCreateGarageKey -->
```go
key := garage.CreateGarageKey("app-key", "storage")
key.Spec.ClusterRef = garagev1beta1.ClusterReference{Name: "garage"}
key.Spec.BucketPermissions = []garagev1beta1.BucketPermission{{
    BucketRef: &garagev1beta1.BucketRef{Name: "app-data"},
    Read:      true,
    Write:     true,
}}
key.Spec.SecretTemplate = &garagev1beta1.SecretTemplate{Name: "app-s3"}

fmt.Println(key.Kind, key.Spec.BucketPermissions[0].BucketRef.Name, key.Spec.SecretTemplate.Name)
```
<!-- doc-example:end -->

The package has no `Set*` or `Add*` helpers: no field of these kinds needs one that [the builder contract](/api-reference/kubernetes-builders/) admits. Labels and annotations use the generic `kubernetes.AddLabel` and `kubernetes.AddAnnotation`.

Some upstream fields have no `omitempty` and are written even when unset, for example `owner: false` on a permission and `neverExpires: false` on a key; `testdata/` shows the exact output.

The kinds this package registers, their scope, and what stated that scope are rows in the generated [Supported kinds and field maturity](/api-reference/api-tables/) tables.

## What the operator does with these objects

These points come from the operator at the pinned release. kure applies none of them.

- **Deleting a `GarageBucket` deletes the bucket** unless `spec.deletionPolicy` is `Retain`: the default is `Delete`. The operator does not empty a bucket: if Garage reports that it is not empty, the `GarageBucket` stays, and the operator keeps retrying the deletion. If the `GarageCluster` is already gone, the `GarageBucket` is removed and the operator deletes no bucket.
- **An omitted `spec.globalAlias` takes `metadata.name`.** The alias must be 3 to 63 lowercase letters, digits, dots or hyphens, and start and end with a letter or digit.
- **A `GarageKey`'s credentials go into a `Secret`** named after the key, or after `spec.secretTemplate.name`, under `access-key-id` and `secret-access-key` unless the template renames those data keys.
- **A reference between Garage objects in different namespaces needs a `GarageReferenceGrant`** in the target namespace. That covers a bucket or key whose `GarageCluster` is elsewhere, and a bucket and key that name each other across namespaces. The grant belongs to whoever administers the target namespace; kure does not build it.
- **The operator's admission webhooks are on by default in its chart**, with certificates from cert-manager unless the installation supplies its own. They refuse some shapes its CustomResourceDefinitions allow, such as a `keyPermissions` entry that grants nothing.

## Validation

The golden tests (`golden_test.go`) build a `GarageBucket` and a `GarageKey`, hold each one to the `CustomResourceDefinition` the pinned operator release ships and to the spec validator the operator exports, and compare it with its fixture under `testdata/`. They do not run the operator's webhooks against a cluster, so reference grants are not checked.

## Related Packages

- [kubernetes-builders](/api-reference/kubernetes-builders/) — broader resource builder family
- [cnpg](/api-reference/cnpg-builders/) — CloudNativePG and Barman Cloud builders, whose backups write to object storage
- [Compatibility matrix](/api-reference/compatibility/) — the operator version these builders are pinned to
