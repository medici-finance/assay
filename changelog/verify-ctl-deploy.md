### Added
- `verifyctl preflight` tells an admin, before the controller is switched on, what is missing or unsafe on a cluster. Every line is OK, NOT OK with the fix, or COULD NOT CHECK. `verifyctl/deploy` also gains a runner image definition and a network probe. With a GitHub App it also tries the App key with a read-only token and checks who may change the records branch, and it is NOT OK until a change to a check or a brief needs its code owner's review. `deploy/app` is the tenant layer for a site with an App.

### Security
- `verifyctl`'s admission policies also protect container results, staging volumes, the controller's keys and the namespaces' own restrictions, and a check can no longer fill a node's disk. The controller sends its credentials only to the forge that a cluster admin named in the policy settings, whatever the Deployment says.
