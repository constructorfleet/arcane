# Resource templates

A source editor has a single primary save action. Saving source persists the selected
resource's draft. Save as template opens its own dialog, names a reusable copy,
and leaves both the source and Docker untouched.

| Source editor    | Template type    | Use template opens            |
| ---------------- | ---------------- | ----------------------------- |
| Compose workload | Compose workload | New Compose workload          |
| Swarm stack      | Swarm stack      | New Swarm stack               |
| Swarm service    | Swarm service    | New independent Swarm service |

A service template captures the selected service and its Compose resources.
Runtime adoption metadata is removed, so deploying an instance cannot attach
to the original service. A selected service that requires sibling services must
be captured from the stack editor as a stack template.

Templates saved in HiveMind live in its template database. The type and optional
workspace files are stored with Compose, override and environment content.
Existing registry and folder templates continue to open as Compose workloads.
External Docker resources remain references. Protected files may be copied only
in SOPS-encrypted form. Before use, the destination must provide any external
resources and keys required by the source. Swarm and standalone Compose deployments decrypt protected files at runtime.
Compose injects protected contents into the container and requires a writable
container filesystem for those services.

The gallery filters by template type independently of local or remote source.
Raw template creation lets you choose the type. Save as template copies the
workspace files referenced by the source.

Using a template opens an editable draft with its own name and destination.
Save the draft to create the managed source. The resulting resource offers Deploy saved source. Its editor also offers
Save & Deploy for changes to an existing source. The template is reusable after either action.

Browser coverage exercises the onboarding Save button, saving a typed template
without creating a resource, routing by template type, and retrying a task's
container link. Backend coverage verifies type and asset validation.
