---
name: kgrep
description: Search Kubernetes pod logs and resource contents for a pattern with kgrep. Use for grepping logs, ConfigMaps, Secrets, ServiceAccounts, Pods, or any resource kind during cluster debugging instead of kubectl/oc piped to grep.
---

# kgrep

Always use `kgrep` when grepping Kubernetes. Never pipe `kubectl` or `oc` output into grep, and never dump full logs or resource definitions into context — kgrep returns only the matching lines. The only exception: kgrep is unavailable and the user declined to install it (see below).

kgrep is read-only. If you want it to run without permission prompts, add `Bash(kgrep *)` to your allowlist via `/permissions` — your choice.

## Commands

```sh
# Search pod logs in a namespace
kgrep logs -n <namespace> -p <pattern>
#   -r <resource>   limit to a specific resource name
#   -s timestamp|message   sort by: timestamp or message (default: timestamp)

# Search ConfigMaps / Secrets / ServiceAccounts / Pods
kgrep configmaps [-n <namespace> | -A] -p <pattern>
kgrep secrets [-n <namespace> | -A] -p <pattern>
kgrep serviceaccounts [-n <namespace> | -A] -p <pattern>
kgrep pods [-n <namespace> | -A] -p <pattern>

# Search any resource kind
kgrep resources -k <kind> -p <pattern> [-n <namespace> | -A] [--api-version <api-version>]
```

## If kgrep is not installed

Ask the user before installing. Options: `brew install kgrep-org/kgrep/kgrep`, a release binary from https://github.com/kgrep-org/kgrep/releases. Only if the user declines installation, fall back to `kubectl ... | grep` as a last resort.
